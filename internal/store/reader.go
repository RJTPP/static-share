// Package store keeps cards as plain files.
//
//	shares/links/<token>      holds the card's id
//	shares/aliases/<alias>    holds the card's id
//	shares/cards/<id>/card.json
//	shares/cards/<id>/files/<version>/
//
// card.json is the source of truth. The links and aliases folders are only an index.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"time"
)

// ErrNotFound means there is no such card, link or alias.
var ErrNotFound = errors.New("store: not found")

// Card is one shared page or small site.
type Card struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"` // the owner's private label
	Token     string    `json:"token"`
	Alias     string    `json:"alias,omitempty"`
	Enabled   bool      `json:"enabled"`
	Version   string    `json:"version"`
	Gate      *Gate     `json:"gate"`
	UnlockKey []byte    `json:"unlockKey"` // signs unlock cookies; replaced to end them
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Gate is the question a visitor must answer. A password is a gate with the prompt "Password".
type Gate struct {
	Prompt     string `json:"prompt"`
	AnswerHash string `json:"answerHash"`
}

// PasswordPrompt is the prompt of a gate that asks for a password.
const PasswordPrompt = "Password"

var (
	idPattern    = regexp.MustCompile(`^[0-9a-f]{16}$`)
	tokenPattern = regexp.MustCompile(`^[2-9A-HJ-NP-Za-km-z]{12}$`)
	aliasPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,38})[a-z0-9]$`)
)

// ValidToken reports whether s looks like a permanent link's token.
func ValidToken(s string) bool { return tokenPattern.MatchString(s) }

// ValidAlias reports whether s can be used as an alias.
func ValidAlias(s string) bool { return aliasPattern.MatchString(s) }

// Reader looks up cards. It never writes, so it works on a read-only folder.
type Reader struct {
	root *os.Root
	base string // path of the shares folder inside root
}

// OpenReader opens the shares folder.
func OpenReader(sharesDir string) (*Reader, error) {
	root, err := os.OpenRoot(sharesDir)
	if err != nil {
		return nil, err
	}
	return &Reader{root: root, base: "."}, nil
}

// Close releases the folder.
func (r *Reader) Close() error { return r.root.Close() }

// ByToken finds the card with this permanent link.
func (r *Reader) ByToken(token string) (*Card, error) {
	if !ValidToken(token) {
		return nil, ErrNotFound
	}
	c, err := r.byIndex("links", token)
	if err == nil && c.Token != token {
		return nil, ErrNotFound
	}
	return c, err
}

// ByAlias finds the card with this alias.
func (r *Reader) ByAlias(alias string) (*Card, error) {
	if !ValidAlias(alias) {
		return nil, ErrNotFound
	}
	c, err := r.byIndex("aliases", alias)
	if err == nil && c.Alias != alias {
		return nil, ErrNotFound
	}
	return c, err
}

// Get finds a card by its id.
func (r *Reader) Get(id string) (*Card, error) {
	if !idPattern.MatchString(id) {
		return nil, ErrNotFound
	}
	b, err := r.root.ReadFile(r.path("cards", id, "card.json"))
	if err != nil {
		return nil, notFound(err)
	}
	var c Card
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.ID != id {
		return nil, errors.New("store: card.json has the wrong id")
	}
	return &c, nil
}

// Files opens the card's current files. Nothing outside that folder can be reached through it.
func (r *Reader) Files(c *Card) (*os.Root, error) {
	if !idPattern.MatchString(c.ID) || c.Version == "" || path.Base(c.Version) != c.Version {
		return nil, ErrNotFound
	}
	root, err := r.root.OpenRoot(r.path("cards", c.ID, "files", c.Version))
	return root, notFound(err)
}

func (r *Reader) byIndex(index, name string) (*Card, error) {
	id, err := r.root.ReadFile(r.path(index, name))
	if err != nil {
		return nil, notFound(err)
	}
	return r.Get(string(id))
}

func (r *Reader) path(parts ...string) string {
	return path.Join(append([]string{r.base}, parts...)...)
}

func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}
