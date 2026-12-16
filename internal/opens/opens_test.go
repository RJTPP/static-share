package opens

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

const site = "0123456789abcdef"

var now = time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC)

func folder(t *testing.T) (string, *os.Root) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return dir, root
}

func recorder(t *testing.T, dir string) *Recorder {
	t.Helper()
	r, err := NewRecorder(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func read(t *testing.T, root *os.Root, now time.Time) Counts {
	t.Helper()
	c, err := Read(root, site, now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCount(t *testing.T) {
	dir, root := folder(t)
	tokyo := Zone("Asia/Tokyo")
	r := recorder(t, dir)
	r.Add(site, now.AddDate(0, 0, -3), time.UTC)
	r.Add(site, now, time.UTC)
	r.Add(site, now, time.UTC)
	r.Add(site, now, tokyo) // it is the 17th there
	r.Add("../admin/owner", now, time.UTC)
	if got := read(t, root, now); len(got.Days) != 0 {
		t.Errorf("before it is saved: %v", got)
	}
	r.Close()

	// After a restart the numbers go on.
	r = recorder(t, dir)
	r.Add(site, now, time.UTC)
	r.Close()
	c := read(t, root, now)
	if got := c.Series(Shown, now, time.UTC); !reflect.DeepEqual(got, []int{1, 0, 0, 3}) {
		t.Errorf("series = %v", got)
	}
	if got := c.Series(Shown, now, tokyo); !reflect.DeepEqual(got, []int{1, 0, 0, 3, 1}) {
		t.Errorf("series in Tokyo = %v", got)
	}
	if got := c.Series(2, now, time.UTC); !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("short series = %v", got)
	}
	if !c.Last.Equal(now) {
		t.Errorf("last = %v", c.Last)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("files: %v", entries)
	}
}

func TestOldDaysGo(t *testing.T) {
	dir, root := folder(t)
	r := recorder(t, dir)
	for i := 400; i >= 0; i-- {
		r.Add(site, now.AddDate(0, 0, -i), time.UTC)
	}
	r.Close()
	b, err := root.ReadFile(site + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var c Counts
	if err := json.Unmarshal(b, &c); err != nil || len(c.Days) != kept+1 || len(b) > 8<<10 {
		t.Errorf("%d days in %d bytes, %v", len(c.Days), len(b), err)
	}
	if n := len(read(t, root, now).Series(Shown, now, time.UTC)); n != Shown {
		t.Errorf("%d days are shown", n)
	}
}

// TestStrangeFiles checks what the admin makes of files that the client should never write.
func TestStrangeFiles(t *testing.T) {
	dir, root := folder(t)
	file := filepath.Join(dir, site+".json")
	for name, text := range map[string]string{
		"damaged": "{", "large": `{"days":{}}` + strings.Repeat(" ", maxFile), "wrong type": `{"days":{"2026-12-16":"many"}}`, "a list": `[1]`,
	} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if c, err := Read(root, site, now); err == nil || len(c.Days) != 0 {
			t.Errorf("%s: %v, %v", name, c, err)
		}
	}
	text := `{"last":"2999-01-01T00:00:00Z","days":{"2026-12-16":2,"2026-12-15":-4,"2026-12-14":99999999999,"2999-01-01":5,"1999-01-01":5,"<script>":1,"2026-13-40":1}}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if c := read(t, root, now); !reflect.DeepEqual(c.Days, map[string]int{"2026-12-16": 2}) || !c.Last.IsZero() {
		t.Errorf("counts = %v", c)
	}
	os.Remove(file)
	outside := filepath.Join(t.TempDir(), "x.json")
	if err := os.WriteFile(outside, []byte(`{"days":{"2026-12-16":2}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	if c, err := Read(root, site, now); err == nil || len(c.Days) != 0 {
		t.Errorf("a link to the outside: %v, %v", c, err)
	}
	os.Remove(file)
	if err := syscall.Mkfifo(file, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := Read(root, site, now); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a pipe was read")
		}
	case <-time.After(5 * time.Second):
		t.Error("a pipe makes the admin wait")
	}
}

func TestFailedSaveIsTriedAgain(t *testing.T) {
	dir, root := folder(t)
	r := recorder(t, dir)
	r.Add(site, now, time.UTC)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	r.Save()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r.Save()
	if c := read(t, root, now); c.Days["2026-12-16"] != 1 {
		t.Errorf("counts = %v", c)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	if _, err := NewRecorder(dir); err == nil {
		t.Error("a folder that cannot be written is accepted")
	}
	os.Chmod(dir, 0o700)
	var none *Recorder // then nothing is counted, and nothing breaks
	none.Add(site, now, time.UTC)
	none.Close()
}

func TestTidy(t *testing.T) {
	dir, root := folder(t)
	for _, name := range []string{site + ".json", "fedcba9876543210.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Tidy(root, []string{site}); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 || entries[0].Name() != site+".json" {
		t.Errorf("left: %v", entries)
	}
}
