package supertuxkart

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tyravex/agent/internal/games/nativeruntime"
)

// WriteBuildContext uses compiled inputs in an agent-owned directory, never owner files.
func WriteBuildContext(directory string) error {
	if err := fs.WalkDir(BuildFiles, ".", func(name string, entry fs.DirEntry, err error) error {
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
	}); err != nil {
		return err
	}
	for name, raw := range map[string]string{
		"bounded_file.py":     nativeruntime.BoundedFiles,
		"stdin_supervisor.py": nativeruntime.StdinSupervisor,
	} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(raw), 0600); err != nil {
			return err
		}
	}
	return nil
}
