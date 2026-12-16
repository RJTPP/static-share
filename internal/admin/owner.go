package admin

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"unicode/utf8"

	"static-share/internal/auth"
	"static-share/internal/store"
)

const (
	ownerFile   = "admin/owner.json"
	minPassword = 12
	maxPassword = 200
)

var (
	errOwnerExists  = errors.New("admin: a password already exists")
	errOwnerChanged = userError("Your password was just changed somewhere else. Log in again with the new one.")
)

// owner is the one account. It is missing until the first visit. Deleting its file starts over.
type owner struct {
	PasswordHash string `json:"passwordHash"`
	SessionKey   []byte `json:"sessionKey"` // signs the login cookie; replaced to end all logins
}

type ownerStore struct {
	root *os.Root
	mu   sync.Mutex
}

// get returns nil when no password exists yet.
func (o *ownerStore) get() (*owner, error) {
	b, err := o.root.ReadFile(ownerFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var w owner
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	if w.PasswordHash == "" || len(w.SessionKey) < 32 {
		return nil, errors.New("admin: owner.json is incomplete")
	}
	return &w, nil
}

// create sets the first password. Only one call can succeed.
func (o *ownerStore) create(password string) (*owner, error) {
	hash, err := auth.Hash(password)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if w, err := o.get(); err != nil || w != nil {
		return nil, errors.Join(err, errOwnerExists)
	}
	return o.write(hash)
}

// change sets a new password and ends all logins. old is the account as it was when the current
// password was checked.
func (o *ownerStore) change(old *owner, password string) (*owner, error) {
	hash, err := auth.Hash(password)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if w, err := o.get(); err != nil || w == nil || !bytes.Equal(w.SessionKey, old.SessionKey) {
		return nil, cmp.Or[error](err, errOwnerChanged)
	}
	return o.write(hash)
}

// logout ends all logins.
func (o *ownerStore) logout() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	w, err := o.get()
	if err != nil || w == nil {
		return err
	}
	_, err = o.write(w.PasswordHash)
	return err
}

func (o *ownerStore) write(hash string) (*owner, error) {
	w := &owner{PasswordHash: hash, SessionKey: make([]byte, 32)}
	rand.Read(w.SessionKey)
	b, err := json.Marshal(w)
	if err != nil {
		return nil, err
	}
	return w, store.WriteFile(o.root, ownerFile, b)
}

// ForgetPassword removes the password. The next visit creates a new one. The sites stay.
func ForgetPassword(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, ownerFile))
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("there is no password yet")
	}
	return err
}

func checkNewPassword(password, again string) error {
	switch n := utf8.RuneCountInString(password); {
	case n < minPassword:
		return userError("Use at least 12 characters. A few random words work well.")
	case n > maxPassword:
		return userError("Use at most 200 characters.")
	case password != again:
		return userError("The two passwords are not the same.")
	}
	return nil
}
