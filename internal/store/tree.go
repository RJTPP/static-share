package store

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
)

// CopyTree gives all files in the folder from a second place, the new folder to. Both are inside
// root. The files of a site are only ever replaced, never changed in place, so the two can share
// them: it takes no time and no room, and what happens to one does not reach the other. On a disk
// without such links the files are copied.
func CopyTree(root *os.Root, from, to string) error {
	if err := root.MkdirAll(to, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(root.FS(), from, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := path.Join(to, name[len(from):])
		if d.IsDir() {
			return root.MkdirAll(target, 0o755)
		}
		if root.Link(name, target) == nil {
			return nil
		}
		return copyFile(root, name, target)
	})
}

func copyFile(root *os.Root, from, to string) error {
	in, err := root.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
