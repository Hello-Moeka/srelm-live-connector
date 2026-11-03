//go:build windows

package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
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
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return nil, fmt.Errorf("LOCALAPPDATA is unavailable")
	}
	return &SessionStore{
		Path: filepath.Join(base, "SrelmB站玩法连接器", "session.dat"),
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
	if err := os.MkdirAll(filepath.Dir(s.Path), 0700); err != nil {
		return fmt.Errorf("create session directory: %w", err)
	}
	if err := fsutil.WriteFileAtomic(s.Path, payload, 0600); err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	return nil
}

func (s *SessionStore) Load() (StoredSession, error) {
	var session StoredSession
	if s == nil || s.Path == "" {
		return session, fmt.Errorf("session path is empty")
	}
	payload, err := os.ReadFile(s.Path)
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
