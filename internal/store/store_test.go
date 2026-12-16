package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// stage makes a folder with one file, ready to publish.
func stage(t *testing.T, s *Store, text string) string {
	t.Helper()
	if err := errors.Join(s.root.RemoveAll("staged"), s.root.MkdirAll("staged", 0o755), s.root.WriteFile("staged/index.html", []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
	return "staged"
}

func create(t *testing.T, s *Store, name string) *Site {
	t.Helper()
	c, err := s.Create(NewID(), name, nil, stage(t, s, name))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func content(t *testing.T, s *Store, token string) string {
	t.Helper()
	c, err := s.ByToken(token)
	if err != nil {
		t.Fatal(err)
	}
	files, err := s.Files(c)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	b, err := files.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantMissing(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("%s: error = %v, want ErrNotFound", what, err)
	}
}

func TestReplaceKeepsTheLink(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "first")
	if _, err := s.Replace(c.ID, stage(t, s, "second"), ""); err != nil {
		t.Fatal(err)
	}
	if got := content(t, s, c.Token); got != "second" {
		t.Errorf("content = %q", got)
	}
	if n := versions(t, s, c.ID); n != 2 {
		t.Errorf("%d versions are kept, want the new files and the ones before", n)
	}

}

// versions counts the sets of files that a site has on disk.
func versions(t *testing.T, s *Store, id string) int {
	t.Helper()
	names, err := s.names("sites", id, "files")
	must(t, err)
	return len(names)
}

func TestUndo(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "one")
	if _, err := s.Undo(c.ID, c.Version); !errors.Is(err, ErrChanged) {
		t.Errorf("a new site has nothing to go back to: %v", err)
	}
	two, err := s.Replace(c.ID, stage(t, s, "two"), "")
	must(t, err)
	three, err := s.Replace(c.ID, stage(t, s, "three"), "")
	must(t, err)
	if n := versions(t, s, c.ID); n != 2 {
		t.Errorf("%d versions are kept, want this one and the one before", n)
	}
	if _, err := s.Undo(c.ID, two.Version); !errors.Is(err, ErrChanged) {
		t.Errorf("undoing an older change: %v", err)
	}
	_, err = s.Undo(c.ID, three.Version)
	must(t, err)
	if got := content(t, s, c.Token); got != "two" || versions(t, s, c.ID) != 1 {
		t.Errorf("after the undo: %q, %d versions", got, versions(t, s, c.ID))
	}
	if _, err := s.Undo(c.ID, two.Version); !errors.Is(err, ErrChanged) {
		t.Errorf("a second undo: %v", err)
	}
}

func TestTidy(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	c := create(t, s, "one")
	two, err := s.Replace(c.ID, stage(t, s, "two"), "")
	must(t, err)
	must(t, s.Tidy(time.Now()))
	s = open(t, dir) // a restart keeps it as well
	if versions(t, s, c.ID) != 2 {
		t.Error("the files before were removed too early")
	}
	must(t, s.Tidy(time.Now().Add(keepPrevious+time.Minute)))
	if versions(t, s, c.ID) != 1 || content(t, s, c.Token) != "two" {
		t.Error("the files before were kept too long, or the current ones are gone")
	}
	if _, err := s.Undo(c.ID, two.Version); !errors.Is(err, ErrChanged) {
		t.Errorf("undo after a day: %v", err)
	}
}

func TestPreviewAddress(t *testing.T) {
	s := open(t, t.TempDir())
	c, err := s.ChangeSettings(func(*Settings) {})
	must(t, err)
	id, now := NewID(), time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	name := func(path string) string { return strings.Trim(strings.TrimPrefix(path, "/p/"), "/") }
	site, draft := name(c.PreviewPath(id, now)), name(c.DraftPath(id, now))
	if got, isDraft, err := c.Preview(site, now); got != id || isDraft || err != nil {
		t.Errorf("site: %q %v %v", got, isDraft, err)
	}
	if got, isDraft, err := c.Preview(draft, now); got != id || !isDraft || err != nil {
		t.Errorf("draft: %q %v %v", got, isDraft, err)
	}
	if c.PreviewPath(id, now.Add(8*time.Hour)) != c.PreviewPath(id, now) {
		t.Error("the address changes during the day")
	}
	_, rest, _ := strings.Cut(site, ".")
	for what, bad := range map[string]string{
		"another site": "site-" + NewID() + "." + rest, "a draft with a site's signature": "draft-" + id + "." + rest,
		"no signature": "site-" + id, "empty": "", "a later end": strings.Replace(site, ".1", ".2", 1),
	} {
		if _, _, err := c.Preview(bad, now); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, _, err := c.Preview(site, now.Add(49*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Errorf("after two days: %v", err)
	}
	if _, _, err := (&Settings{}).Preview(site, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("without a key: %v", err)
	}
}

func TestFailedReplaceKeepsTheFiles(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "first")
	if _, err := s.Replace(c.ID, "nothing-here", ""); err == nil {
		t.Fatal("want an error")
	}
	if got := content(t, s, c.Token); got != "first" {
		t.Errorf("content = %q", got)
	}
}

func TestNewLink(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "site")
	must(t, s.SetAlias(c.ID, "my-site", ""))

	kept, err := s.NewLink(c.ID, false)
	must(t, err)
	_, err = s.ByToken(c.Token)
	wantMissing(t, "old link", err)
	if got, err := s.ByAlias("my-site"); err != nil || got.Token != kept.Token {
		t.Errorf("the alias should follow the site: %v, %v", got, err)
	}
	if string(kept.UnlockKey) == string(c.UnlockKey) {
		t.Error("the unlock key was not replaced")
	}

	_, err = s.NewLink(c.ID, true)
	must(t, err)
	_, err = s.ByAlias("my-site")
	wantMissing(t, "dropped alias", err)
}

func TestAlias(t *testing.T) {
	s := open(t, t.TempDir())
	a, b := create(t, s, "a"), create(t, s, "b")

	for _, bad := range []string{"ab", "-abc", "abc-", "Abc", "a b c", "a/b/c", "../abc", "café"} {
		if err := s.SetAlias(a.ID, bad, ""); !errors.Is(err, ErrBadAlias) {
			t.Errorf("alias %q: error = %v", bad, err)
		}
	}

	must(t, s.SetAlias(a.ID, "christmas", ""))
	var taken *AliasTakenError
	if err := s.SetAlias(b.ID, "christmas", ""); !errors.As(err, &taken) || taken.Site.ID != a.ID {
		t.Fatalf("error = %v, want AliasTakenError for site a", err)
	}
	must(t, s.SetAlias(b.ID, "christmas", a.ID))
	if got, err := s.ByAlias("christmas"); err != nil || got.ID != b.ID {
		t.Errorf("the alias did not move: %v, %v", got, err)
	}
	if got, _ := s.Get(a.ID); got.Alias != "" {
		t.Errorf("the old site still has alias %q", got.Alias)
	}

	must(t, s.SetAlias(b.ID, "new-year", ""))
	_, err := s.ByAlias("christmas")
	wantMissing(t, "renamed alias", err)
	must(t, s.SetAlias(b.ID, "", ""))
	_, err = s.ByAlias("new-year")
	wantMissing(t, "removed alias", err)
}

func TestDelete(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "site")
	must(t, s.SetAlias(c.ID, "my-site", ""))
	must(t, s.Delete(c.ID))
	_, err := s.ByToken(c.Token)
	wantMissing(t, "link", err)
	_, err = s.ByAlias("my-site")
	wantMissing(t, "alias", err)
	for _, dir := range []string{"links", "aliases", "sites"} {
		if names, _ := s.names(dir); len(names) != 0 {
			t.Errorf("%s still holds %v", dir, names)
		}
	}
}

// TestSweep starts from what an interrupted change can leave behind.
func TestSweep(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	c := create(t, s, "site")
	must(t, s.SetAlias(c.ID, "my-site", ""))
	shares := filepath.Join(dir, "shares")
	half := filepath.Join(shares, "sites", "00000000000000ff", "files", "v")
	must(t, errors.Join(
		os.MkdirAll(half, 0o755),
		os.MkdirAll(filepath.Join(shares, "sites", c.ID, "files", "old"), 0o755),
		os.WriteFile(filepath.Join(shares, "links", "abcdefghijkm"), []byte(c.ID), 0o644),
		os.WriteFile(filepath.Join(shares, "aliases", "stale"), []byte(c.ID), 0o644),
		os.Remove(filepath.Join(shares, "links", c.Token)),
	))

	s = open(t, dir)
	if got := content(t, s, c.Token); got != "site" {
		t.Errorf("content = %q", got)
	}
	if _, err := s.ByAlias("my-site"); err != nil {
		t.Errorf("alias: %v", err)
	}
	for index, want := range map[string]string{"links": c.Token, "aliases": "my-site", "sites": c.ID} {
		if names, _ := s.names(index); len(names) != 1 || names[0] != want {
			t.Errorf("%s = %v, want only %s", index, names, want)
		}
	}
	if versions, _ := s.names("sites", c.ID, "files"); len(versions) != 1 {
		t.Errorf("versions = %v", versions)
	}
}

func TestTokens(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		token := randomToken()
		if !ValidToken(token) || seen[token] {
			t.Fatalf("bad or repeated token %q", token)
		}
		seen[token] = true
	}
}

// TestReadOnly covers the client's view: the folder is mounted read-only.
func TestReadOnly(t *testing.T) {
	dir := t.TempDir()
	c := create(t, open(t, dir), "site")
	r, err := OpenReader(filepath.Join(dir, "shares"))
	must(t, err)
	defer r.Close()
	if got, err := r.ByToken(c.Token); err != nil || got.ID != c.ID {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"", "..", "../admin", "abcdefghijk/", "abcdefghijkmn"} {
		_, err := r.ByToken(bad)
		wantMissing(t, bad, err)
	}
}

func TestReplaceOnlyTheExpectedVersion(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "first")
	newer, err := s.Replace(c.ID, stage(t, s, "second"), c.Version)
	must(t, err)
	if _, err := s.Replace(c.ID, stage(t, s, "from first"), c.Version); !errors.Is(err, ErrChanged) {
		t.Errorf("error = %v, want ErrChanged", err)
	}
	if got := content(t, s, newer.Token); got != "second" {
		t.Errorf("content = %q", got)
	}
}

// TestFailedWriteGivesFilesBack makes site.json impossible to replace.
func TestFailedWriteKeepsTheNewFiles(t *testing.T) {
	s := open(t, t.TempDir())
	c := create(t, s, "first")
	dir := filepath.Join(s.root.Name(), "shares", "sites", c.ID)
	must(t, os.Chmod(dir, 0o555))
	defer os.Chmod(dir, 0o755)
	if _, err := s.Replace(c.ID, stage(t, s, "second"), ""); err == nil {
		t.Fatal("want an error")
	}
	if got := content(t, s, c.Token); got != "first" {
		t.Errorf("content = %q", got)
	}
	if _, err := s.root.Stat("staged/index.html"); err != nil {
		t.Errorf("the new files are gone: %v", err)
	}
	if n := versions(t, s, c.ID); n != 1 {
		t.Errorf("%d versions are kept", n)
	}
}

// TestStoppedReplace covers a stop after the files were taken and before the site uses them.
func TestStoppedReplace(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	c := create(t, s, "first")
	half := *c
	half.Version = "20991231T000000Z-00000000"
	must(t, s.takeFiles(&half, stage(t, s, "second")))
	s = open(t, dir)
	if versions(t, s, c.ID) != 1 || content(t, s, c.Token) != "first" {
		t.Error("the half-finished change was not cleared up")
	}
	if b, err := s.root.ReadFile("staged/index.html"); err != nil || string(b) != "second" {
		t.Errorf("the new files are gone: %v", err)
	}
}

// TestTidyGoesOn checks that one site that cannot be written does not keep the others' old files.
func TestTidyGoesOn(t *testing.T) {
	s := open(t, t.TempDir())
	a, b := create(t, s, "a"), create(t, s, "b")
	for _, c := range []*Site{a, b} { // whichever comes first
		for _, each := range []*Site{a, b} {
			_, err := s.Replace(each.ID, stage(t, s, "new"), "")
			must(t, err)
		}
		dir := filepath.Join(s.root.Name(), "shares", "sites", c.ID)
		must(t, os.Chmod(dir, 0o555))
		if s.Tidy(time.Now().Add(2*keepPrevious)) == nil {
			t.Error("want an error")
		}
		must(t, os.Chmod(dir, 0o755))
	}
	must(t, s.Tidy(time.Now().Add(2*keepPrevious)))
	if versions(t, s, a.ID) != 1 || versions(t, s, b.ID) != 1 {
		t.Errorf("%d and %d versions are kept", versions(t, s, a.ID), versions(t, s, b.ID))
	}
}

func TestMoveAliasOnlyFromTheNamedSite(t *testing.T) {
	s := open(t, t.TempDir())
	a, b, c := create(t, s, "a"), create(t, s, "b"), create(t, s, "c")
	must(t, s.SetAlias(b.ID, "christmas", ""))
	var taken *AliasTakenError
	if err := s.SetAlias(c.ID, "christmas", a.ID); !errors.As(err, &taken) || taken.Site.ID != b.ID {
		t.Errorf("error = %v, want AliasTakenError for site b", err)
	}
}

func TestWriteFileLeavesOthersAlone(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	must(t, err)
	defer root.Close()
	must(t, root.WriteFile("a.tmp", []byte("mine"), 0o644))
	must(t, WriteFile(root, "a", []byte("x")))
	if b, _ := root.ReadFile("a.tmp"); string(b) != "mine" {
		t.Errorf("a.tmp = %q", b)
	}
	if entries, _ := os.ReadDir(root.Name()); len(entries) != 2 {
		t.Errorf("leftovers: %v", entries)
	}
}
