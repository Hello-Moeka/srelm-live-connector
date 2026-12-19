//go:build windows

package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"lockchain-base/internal/appdirs"
	"lockchain-base/internal/fsutil"
)

const (
	sessionFileMagic = "SRELM-DPAPI-1\n"
	maxSessionFile   = 8 << 20
)

var (
	ErrSessionNotFound = errors.New("session not found")
	sessionEntropy     = []byte("SrelmBilibiliConnector/session/v1")
)

type SessionCookie struct {
	Host     string `json:"host"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Path     string `json:"path,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HttpOnly bool   `json:"httpOnly,omitempty"`
}

type StoredSession struct {
	Version         int             `json:"version"`
	Cookies         []SessionCookie `json:"cookies"`
	Uname           string          `json:"uname"`
	UID             int64           `json:"uid"`
	LoggedInAt      string          `json:"loggedInAt"`
	LastValidatedAt string          `json:"lastValidatedAt"`
}

type SessionStorage interface {
	Save(StoredSession) error
	Load() (StoredSession, error)
	Delete() error
}

type SessionStore struct {
	Path string
}

func DefaultSessionStore() (*SessionStore, error) {
	dirs := appdirs.Default()
	if strings.TrimSpace(dirs.Root) == "" {
		return nil, fmt.Errorf("user data directory is unavailable")
	}
	return &SessionStore{
		Path: dirs.SessionPath(),
	}, nil
}

func NewSessionStore(path string) *SessionStore {
	return &SessionStore{Path: path}
}

func (s *SessionStore) Save(session StoredSession) error {
	if s == nil || s.Path == "" {
		return fmt.Errorf("session path is empty")
	}
	if session.Version == 0 {
		session.Version = 1
	}
	if len(session.Cookies) == 0 {
		return fmt.Errorf("session has no cookies")
	}
	plain, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	defer wipe(plain)

	protected, err := protectData(plain)
	if err != nil {
		return fmt.Errorf("protect session: %w", err)
	}
	defer wipe(protected)

	payload := make([]byte, 0, len(sessionFileMagic)+len(protected))
	payload = append(payload, sessionFileMagic...)
	payload = append(payload, protected...)
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create session directory: %w", err)
	}
	// 先写入同目录临时文件并施加当前用户专属 DACL 后再原子重命名，消除落盘后 ACL 窗口。
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(s.Path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create session temp: %w", err)
	}
	tempPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tempPath)
	}
	if err := tmp.Chmod(0600); err != nil {
		cleanup()
		return fmt.Errorf("chmod session temp: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write session temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync session temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close session temp: %w", err)
	}
	if err := restrictSessionFileToCurrentUser(tempPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("restrict session ACL: %w", err)
	}
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tempPath, s.Path)
		if renameErr == nil {
			break
		}
		if attempt < 4 {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if renameErr != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("write session: %w", renameErr)
	}
	return nil
}

func (s *SessionStore) Load() (StoredSession, error) {
	var session StoredSession
	if s == nil || s.Path == "" {
		return session, fmt.Errorf("session path is empty")
	}
	if isReparse, rerr := fsutil.IsReparseOrSymlink(s.Path); rerr == nil && isReparse {
		return session, fmt.Errorf("session path is a symlink or reparse point")
	}
	payload, err := fsutil.ReadFileLimited(s.Path, maxSessionFile)
	if err != nil {
		if os.IsNotExist(err) {
			return session, ErrSessionNotFound
		}
		return session, fmt.Errorf("read session: %w", err)
	}
	if len(payload) > maxSessionFile || !bytes.HasPrefix(payload, []byte(sessionFileMagic)) {
		return session, fmt.Errorf("invalid session file")
	}
	protected := append([]byte(nil), payload[len(sessionFileMagic):]...)
	defer wipe(protected)
	plain, err := unprotectData(protected)
	if err != nil {
		return session, fmt.Errorf("unprotect session: %w", err)
	}
	defer wipe(plain)
	if err := json.Unmarshal(plain, &session); err != nil {
		return session, fmt.Errorf("decode session: %w", err)
	}
	if session.Version != 1 || len(session.Cookies) == 0 {
		return StoredSession{}, fmt.Errorf("unsupported session")
	}
	return session, nil
}

func (s *SessionStore) Delete() error {
	if s == nil || s.Path == "" {
		return nil
	}
	err := os.Remove(s.Path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *SessionStore) QuarantineCorrupt() (string, error) {
	if s == nil || s.Path == "" {
		return "", fmt.Errorf("session path is empty")
	}
	quarantined, err := quarantineSessionFile(s.Path)
	if err != nil {
		return "", fmt.Errorf("quarantine session: %w", err)
	}
	_ = restrictSessionFileToCurrentUser(quarantined)
	return quarantined, nil
}

func restrictSessionFileToCurrentUser(path string) error {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	sid := user.User.Sid.String()
	sddl := fmt.Sprintf("D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;%s)", sid)
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	)
}

func protectData(plain []byte) ([]byte, error) {
	return cryptData(plain, true)
}

func unprotectData(protected []byte) ([]byte, error) {
	return cryptData(protected, false)
}

func cryptData(input []byte, protect bool) ([]byte, error) {
	if len(input) == 0 {
		return nil, fmt.Errorf("empty input")
	}
	inBlob := windows.DataBlob{
		Size: uint32(len(input)),
		Data: &input[0],
	}
	entropyBlob := windows.DataBlob{
		Size: uint32(len(sessionEntropy)),
		Data: &sessionEntropy[0],
	}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(
			&inBlob,
			nil,
			&entropyBlob,
			0,
			nil,
			windows.CRYPTPROTECT_UI_FORBIDDEN,
			&out,
		)
	} else {
		err = windows.CryptUnprotectData(
			&inBlob,
			nil,
			&entropyBlob,
			0,
			nil,
			windows.CRYPTPROTECT_UI_FORBIDDEN,
			&out,
		)
	}
	if err != nil {
		return nil, err
	}
	if out.Data == nil || out.Size == 0 {
		return nil, fmt.Errorf("empty DPAPI output")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	result := make([]byte, int(out.Size))
	copy(result, unsafe.Slice(out.Data, int(out.Size)))
	return result, nil
}

func wipe(data []byte) {
	for i := range data {
		data[i] = 0
	}
}
