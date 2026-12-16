package store

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// ErrBadAlias means the alias has the wrong form.
var ErrBadAlias = errors.New("store: an alias is 3 to 40 lowercase letters, digits and hyphens")

// AliasTakenError means another card has the alias.
type AliasTakenError struct{ Card *Card }

func (e *AliasTakenError) Error() string { return "store: the alias belongs to another card" }

// Store reads and changes cards. Only one process may use it at a time.
type Store struct {
	Reader
	mu sync.Mutex
}

// Open prepares the data folder for changes and clears up after an interrupted one.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return nil, err
	}
	s := &Store{Reader: Reader{root: root, base: "shares"}}
	for _, dir := range []string{"links", "aliases", "cards"} {
		if err := root.MkdirAll(s.path(dir), 0o755); err != nil {
			return nil, err
		}
	}
	return s, s.sweep()
}

// Root is the whole data folder.
func (s *Store) Root() *os.Root { return s.root }

// List returns all cards, the last changed first.
func (s *Store) List() ([]*Card, error) {
	ids, err := s.names("cards")
	if err != nil {
		return nil, err
	}
	var cards []*Card
	for _, id := range ids {
		c, err := s.Get(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("card %s: %w", id, err)
		}
		cards = append(cards, c)
	}
	slices.SortFunc(cards, func(a, b *Card) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	})
	return cards, nil
}

// Create adds a card and moves the files in from dir, a path inside Root.
func (s *Store) Create(name string, gate *Gate, dir string) (*Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	token, err := s.newToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	c := &Card{
		ID: randomHex(8), Name: name, Token: token, Enabled: true, Version: newVersion(now),
		Gate: gate, UnlockKey: randomBytes(32), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.moveFiles(c, dir); err != nil {
		return nil, err
	}
	if err := s.writeFile(s.path("links", token), []byte(c.ID)); err != nil {
		return nil, err
	}
	return c, s.write(c) // the card exists from here on
}

// Replace swaps the card's files for those in dir, a path inside Root. The link stays.
func (s *Store) Replace(id, dir string) (*Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	old := c.Version
	c.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	c.Version = newVersion(c.UpdatedAt)
	if err := s.moveFiles(c, dir); err != nil {
		return nil, err
	}
	if err := s.write(c); err != nil {
		return nil, err
	}
	s.remove("cards", id, "files", old)
	return c, nil
}

// SetName changes the owner's label.
func (s *Store) SetName(id, name string) error {
	return s.change(id, func(c *Card) { c.Name = name })
}

// SetEnabled turns the card on or off.
func (s *Store) SetEnabled(id string, on bool) error {
	return s.change(id, func(c *Card) { c.Enabled = on })
}

// SetGate changes or removes the gate. Everyone has to unlock the card again.
func (s *Store) SetGate(id string, gate *Gate) error {
	return s.change(id, func(c *Card) { c.Gate, c.UnlockKey = gate, randomBytes(32) })
}

// SetAlias gives the card an alias, or removes it when alias is empty. If another card has the
// alias it returns an AliasTakenError, unless move is set.
func (s *Store) SetAlias(id, alias string, move bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return err
	}
	if c.Alias == alias {
		return nil
	}
	if alias != "" {
		if !ValidAlias(alias) {
			return ErrBadAlias
		}
		if _, err := s.ByToken(alias); err == nil {
			return ErrBadAlias
		}
		owner, err := s.ByAlias(alias)
		switch {
		case err == nil && !move:
			return &AliasTakenError{owner}
		case err == nil:
			owner.Alias = ""
			if err := s.write(owner); err != nil {
				return err
			}
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := s.writeFile(s.path("aliases", alias), []byte(id)); err != nil {
			return err
		}
	}
	old := c.Alias
	c.Alias = alias
	if err := s.write(c); err != nil {
		return err
	}
	if old != "" {
		s.remove("aliases", old)
	}
	return nil
}

// NewLink gives the card a new token. The old link and all unlocks stop working.
func (s *Store) NewLink(id string, dropAlias bool) (*Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	token, err := s.newToken()
	if err != nil {
		return nil, err
	}
	if err := s.writeFile(s.path("links", token), []byte(id)); err != nil {
		return nil, err
	}
	oldToken, oldAlias := c.Token, c.Alias
	c.Token, c.UnlockKey = token, randomBytes(32)
	if dropAlias {
		c.Alias = ""
	}
	if err := s.write(c); err != nil {
		return nil, err
	}
	s.remove("links", oldToken)
	if dropAlias && oldAlias != "" {
		s.remove("aliases", oldAlias)
	}
	return c, nil
}

// Delete removes the card and its files.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return err
	}
	if err := s.root.Remove(s.path("cards", id, "card.json")); err != nil {
		return err
	}
	s.remove("links", c.Token)
	if c.Alias != "" {
		s.remove("aliases", c.Alias)
	}
	s.remove("cards", id)
	return nil
}

func (s *Store) change(id string, edit func(*Card)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.Get(id)
	if err != nil {
		return err
	}
	edit(c)
	return s.write(c)
}

func (s *Store) write(c *Card) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return s.writeFile(s.path("cards", c.ID, "card.json"), append(b, '\n'))
}

func (s *Store) writeFile(name string, data []byte) error { return WriteFile(s.root, name, data) }

func (s *Store) moveFiles(c *Card, dir string) error {
	files := s.path("cards", c.ID, "files")
	if err := s.root.MkdirAll(files, 0o755); err != nil {
		return err
	}
	return s.root.Rename(dir, path.Join(files, c.Version))
}

// remove deletes something that no card uses any more. A failure is harmless: the next sweep
// tries again.
func (s *Store) remove(parts ...string) { _ = s.root.RemoveAll(s.path(parts...)) }

// sweep removes what an interrupted change left behind and completes the index.
func (s *Store) sweep() error {
	ids, err := s.names("cards")
	if err != nil {
		return err
	}
	links, aliases := map[string]string{}, map[string]string{}
	for _, id := range ids {
		c, err := s.Get(id)
		if errors.Is(err, ErrNotFound) {
			s.remove("cards", id)
			continue
		}
		if err != nil {
			return fmt.Errorf("card %s: %w", id, err)
		}
		links[c.Token] = id
		if c.Alias != "" {
			aliases[c.Alias] = id
		}
		versions, err := s.names("cards", id, "files")
		if err != nil {
			return err
		}
		for _, v := range versions {
			if v != c.Version {
				s.remove("cards", id, "files", v)
			}
		}
		_ = s.root.Remove(s.path("cards", id, "card.json"+tempSuffix))
	}
	return errors.Join(s.syncIndex("links", links), s.syncIndex("aliases", aliases))
}

func (s *Store) syncIndex(index string, want map[string]string) error {
	names, err := s.names(index)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := want[name]; !ok {
			s.remove(index, name)
		}
	}
	for name, id := range want {
		if got, err := s.root.ReadFile(s.path(index, name)); err != nil || string(got) != id {
			if err := s.writeFile(s.path(index, name), []byte(id)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) names(parts ...string) ([]string, error) {
	entries, err := fs.ReadDir(s.root.FS(), s.path(parts...))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, err
}

const tempSuffix = ".tmp"

// WriteFile replaces a file in one step, so a reader sees the old or the new content, never part
// of it. Callers must not write the same file at the same time.
func WriteFile(root *os.Root, name string, data []byte) error {
	temp := name + tempSuffix
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return root.Rename(temp, name)
}

// tokenAlphabet leaves out look-alikes: 0 O 1 l I.
const tokenAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func (s *Store) newToken() (string, error) {
	for range 10 {
		token := randomToken()
		_, errToken := s.ByToken(token)
		_, errAlias := s.ByAlias(token)
		if errors.Is(errToken, ErrNotFound) && errors.Is(errAlias, ErrNotFound) {
			return token, nil
		}
	}
	return "", errors.New("store: could not make a new link")
}

func randomToken() string {
	var b strings.Builder
	limit := byte(256 / len(tokenAlphabet) * len(tokenAlphabet))
	for b.Len() < 12 {
		for _, r := range randomBytes(16) {
			// Bytes past the last full round would favour some characters.
			if r < limit && b.Len() < 12 {
				b.WriteByte(tokenAlphabet[int(r)%len(tokenAlphabet)])
			}
		}
	}
	return b.String()
}

func newVersion(t time.Time) string { return t.Format("20060102T150405Z") + "-" + randomHex(4) }

func randomHex(n int) string { return hex.EncodeToString(randomBytes(n)) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never returns an error
	return b
}
