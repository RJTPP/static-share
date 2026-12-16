package opens

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestUnreadableForNow checks that counts which cannot be read for a while are not written over.
func TestUnreadableForNow(t *testing.T) {
	dir, root := folder(t)
	r := recorder(t, dir)
	for range 5 {
		r.Add(site, time.Now(), time.UTC)
	}
	r.Close()
	file := filepath.Join(dir, site+".json")
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	r = recorder(t, dir)
	r.Add(site, time.Now(), time.UTC)
	r.Save()
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, time.Now()).Series(1, time.Now(), time.UTC); got[0] != 5 {
		t.Errorf("written over: %v", got)
	}
	r.Save()
	if got := read(t, root, time.Now()).Series(1, time.Now(), time.UTC); got[0] != 6 {
		t.Errorf("after it can be read again: %v", got)
	}
}
