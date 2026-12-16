package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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
	if err := errors.Join(s.root.MkdirAll("staged", 0o755), s.root.WriteFile("staged/index.html", []byte(text), 0o644)); err != nil {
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
	if versions, _ := s.names("sites", c.ID, "files"); len(versions) != 1 {
		t.Errorf("old files were kept: %v", versions)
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
func TestFailedWriteGivesFilesBack(t *testing.T) {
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
