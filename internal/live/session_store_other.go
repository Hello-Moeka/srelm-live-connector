//go:build !windows

package live

import "errors"

var ErrSessionNotFound = errors.New("session not found")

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
	return nil, errors.New("DPAPI is only available on Windows")
}

func NewSessionStore(path string) *SessionStore {
	return &SessionStore{Path: path}
}

func (s *SessionStore) Save(StoredSession) error {
	return errors.New("DPAPI is only available on Windows")
}

func (s *SessionStore) Load() (StoredSession, error) {
	return StoredSession{}, errors.New("DPAPI is only available on Windows")
}

func (s *SessionStore) Delete() error {
	return nil
}

func (s *SessionStore) QuarantineCorrupt() (string, error) {
	if s == nil || s.Path == "" {
		return "", errors.New("session path is empty")
	}
	return quarantineSessionFile(s.Path)
}
