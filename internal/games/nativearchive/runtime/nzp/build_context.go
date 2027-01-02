package nzp

import (
	"io/fs"
	"os"
	"path/filepath"
)

// WriteBuildContext copies only compiled inputs, including the reviewed server-only vendor directory.
// The destination is a private agent-created temporary directory, never an owner-selected project.
func WriteBuildContext(directory string) error {
	return fs.WalkDir(BuildFiles, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		target := filepath.Join(directory, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.Mkdir(target, 0700)
		}
		raw, err := BuildFiles.ReadFile(name)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0600)
	})
}
