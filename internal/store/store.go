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

// ErrChanged means the site's files are not the expected ones any more.
var ErrChanged = errors.New("store: the site has newer files")

// AliasTakenError means another site has the alias.
type AliasTakenError struct{ Site *Site }

func (e *AliasTakenError) Error() string { return "store: the alias belongs to another site" }

// Store reads and changes sites. Only one process may use it at a time.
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
	for _, dir := range []string{"links", "aliases", "sites"} {
		if err := root.MkdirAll(s.path(dir), 0o755); err != nil {
			return nil, err
		}
	}
	return s, s.sweep()
}

// FilesPath is where the site's current files are, inside Root.
func (s *Store) FilesPath(c *Site) string { return s.path("sites", c.ID, "files", c.Version) }

// Root is the whole data folder.
func (s *Store) Root() *os.Root { return s.root }

// List returns all sites, the last changed first.
func (s *Store) List() ([]*Site, error) {
	ids, err := s.names("sites")
	if err != nil {
		return nil, err
	}
	var sites []*Site
	for _, id := range ids {
		c, err := s.Get(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("site %s: %w", id, err)
		}
		sites = append(sites, c)
	}
	slices.SortFunc(sites, func(a, b *Site) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	})
	return sites, nil
}

// Create adds a site with a new id from NewID and the files in dir, a path inside Root. dir stays, so
// nothing is lost if this stops halfway. The caller removes it afterwards. ready runs just before the
// site exists, for what has to be in place by then. If it fails, nothing has changed.
func (s *Store) Create(id, name string, gate *Gate, dir string, ready ...func(*Site) error) (*Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.Get(id); !errors.Is(err, ErrNotFound) || !idPattern.MatchString(id) {
		return nil, errors.New("store: the new id cannot be used")
	}
	token, err := s.newToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	c := &Site{
		ID: id, Name: name, Token: token, Enabled: true, Version: newVersion(now),
		Gate: gate, UnlockKey: randomBytes(32), CreatedAt: now, UpdatedAt: now,
	}
	err = s.takeFiles(c, dir)
	if err == nil {
		err = s.writeFile(s.path("links", token), []byte(c.ID))
	}
	for _, do := range ready {
		if err == nil {
			err = do(c)
		}
	}
	if err == nil {
		err = s.write(c) // the site exists from here on
	}
	if err != nil {
		s.remove("links", token)
		s.remove("sites", c.ID)
		return nil, err
	}
	return c, nil
}

// keepPrevious is how long the files before the last change are kept.
const keepPrevious = 24 * time.Hour

// Replace swaps the site's files for those in dir, a path inside Root. The link stays, and the files
// before are kept for a while. dir stays and ready runs as for Create. With a version, it returns
// ErrChanged when the site's files are not that version any more.
func (s *Store) Replace(id, dir, version string, ready ...func(*Site) error) (*Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if version != "" && c.Version != version {
		return nil, ErrChanged
	}
	oldest := c.Previous
	c.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	c.Previous, c.Version = c.Version, newVersion(c.UpdatedAt)
	err = s.takeFiles(c, dir)
	for _, do := range ready {
		if err == nil {
			err = do(c)
		}
	}
	if err == nil {
		err = s.write(c) // the new files are live from here on
	}
	if err != nil {
		s.remove("sites", id, "files", c.Version)
		return nil, err
	}
	if oldest != "" {
		s.remove("sites", id, "files", oldest)
	}
	return c, nil
}

// Undo goes back to the files before the last change. version is the one to undo. It returns
// ErrChanged when the site has other files by now, or when the ones before are gone.
func (s *Store) Undo(id, version string) (*Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if c.Version != version || c.Previous == "" {
		return nil, ErrChanged
	}
	if _, err := s.root.Stat(s.path("sites", id, "files", c.Previous)); err != nil {
		return nil, ErrChanged
	}
	c.Version, c.Previous = c.Previous, ""
	c.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	if err := s.write(c); err != nil {
		return nil, err
	}
	s.remove("sites", id, "files", version)
	return c, nil
}

// Tidy removes the files before a change once it is too late to go back. Call it now and then.
func (s *Store) Tidy(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.names("sites")
	if err != nil {
		return err
	}
	for _, id := range ids {
		c, getErr := s.Get(id)
		if getErr != nil || c.Previous == "" || now.Sub(c.UpdatedAt) < keepPrevious {
			continue
		}
		old := c.Previous
		c.Previous = ""
		if writeErr := s.write(c); writeErr != nil { // the next time tries again
			err = errors.Join(err, writeErr)
			continue
		}
		s.remove("sites", id, "files", old)
	}
	return err
}

// SetName changes the owner's label.
func (s *Store) SetName(id, name string) error {
	return s.change(id, func(c *Site) { c.Name = name })
}

// SetEnabled turns the site on or off.
func (s *Store) SetEnabled(id string, on bool) error {
	return s.change(id, func(c *Site) { c.Enabled = on })
}

// SetGate changes or removes the gate. Everyone has to unlock the site again, unless only the
// sender's name is new.
func (s *Store) SetGate(id string, gate *Gate) error {
	return s.change(id, func(c *Site) {
		same := gate != nil && c.Gate != nil && gate.Prompt == c.Gate.Prompt && gate.AnswerHash == c.Gate.AnswerHash
		c.Gate = gate
		if !same {
			c.UnlockKey = randomBytes(32)
		}
	})
}

// NewRound forgets the wrong answers on the site. Those who have unlocked it stay in.
func (s *Store) NewRound(id string) error {
	return s.change(id, func(c *Site) { c.Round++ })
}

// SetAlias gives the site an alias, or removes it when alias is empty. If another site has the
// alias it returns an AliasTakenError, unless moveFrom is that site's id.
func (s *Store) SetAlias(id, alias, moveFrom string) error {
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
		case err == nil && owner.ID != moveFrom:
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

// NewLink gives the site a new token. The old link and all unlocks stop working.
func (s *Store) NewLink(id string, dropAlias bool) (*Site, error) {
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

// Delete removes the site and its files.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.Get(id)
	if err != nil {
		return err
	}
	if err := s.root.Remove(s.path("sites", id, "site.json")); err != nil {
		return err
	}
	s.remove("links", c.Token)
	if c.Alias != "" {
		s.remove("aliases", c.Alias)
	}
	s.remove("sites", id)
	return nil
}

func (s *Store) change(id string, edit func(*Site)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.Get(id)
	if err != nil {
		return err
	}
	edit(c)
	return s.write(c)
}

func (s *Store) write(c *Site) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return s.writeFile(s.path("sites", c.ID, "site.json"), append(b, '\n'))
}

func (s *Store) writeFile(name string, data []byte) error { return WriteFile(s.root, name, data) }

func (s *Store) takeFiles(c *Site, dir string) error {
	return CopyTree(s.root, dir, s.path("sites", c.ID, "files", c.Version))
}

// remove deletes something that no site uses any more. A failure is harmless: the next sweep
// tries again.
func (s *Store) remove(parts ...string) { _ = s.root.RemoveAll(s.path(parts...)) }

// sweep removes what an interrupted change left behind and completes the index.
func (s *Store) sweep() error {
	ids, err := s.names("sites")
	if err != nil {
		return err
	}
	links, aliases := map[string]string{}, map[string]string{}
	for _, id := range ids {
		c, err := s.Get(id)
		if errors.Is(err, ErrNotFound) {
			s.remove("sites", id)
			continue
		}
		if err != nil {
			return fmt.Errorf("site %s: %w", id, err)
		}
		links[c.Token] = id
		if c.Alias != "" {
			aliases[c.Alias] = id
		}
		versions, err := s.names("sites", id, "files")
		if err != nil {
			return err
		}
		for _, v := range versions {
			if v != c.Version && v != c.Previous {
				s.remove("sites", id, "files", v)
			}
		}
		names, err := s.names("sites", id)
		if err != nil {
			return err
		}
		for _, name := range names {
			if strings.HasPrefix(name, tempPrefix) {
				s.remove("sites", id, name)
			}
		}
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

// tempPrefix starts the name of a half-written file. A site never holds a file with such a name,
// because hidden files are left out of uploads.
const tempPrefix = ".tmp-"

// WriteFile replaces a file in one step, so a reader sees the old or the new content, never part
// of it.
func WriteFile(root *os.Root, name string, data []byte) error {
	temp := path.Join(path.Dir(name), tempPrefix+randomHex(8))
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = root.Rename(temp, name)
	}
	if err != nil {
		_ = root.Remove(temp)
	}
	return err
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

// NewID makes an id for a site.
func NewID() string { return randomHex(8) }

func newVersion(t time.Time) string { return t.Format("20060102T150405Z") + "-" + randomHex(4) }

func randomHex(n int) string { return hex.EncodeToString(randomBytes(n)) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never returns an error
	return b
}
