package workspacefs

import (
	"archive/zip"
	"github.com/Tyravex/agent/internal/software"
	"io"
	"os"
	"path"
)

func isQuiltLauncher(archive *zip.Reader) bool { return software.IsQuiltLauncher(archive) }

// Only the fixed, generated launcher binding is published, never a path supplied by an Egg.
func publishQuiltCompanion(root *os.Root, directory string) error {
	name := software.QuiltLauncherProperties
	source := path.Join(directory, name)
	info, err := root.Lstat(source)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 {
		return ErrPath
	}
	file, err := root.Open(source)
	if err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(file, 1025))
	file.Close()
	if err != nil || string(body) != software.QuiltLauncherConfiguration {
		return ErrPath
	}
	if err = check(root, name, true, true); err != nil {
		return err
	}
	if previous, err := root.Lstat(name); err == nil && !previous.Mode().IsRegular() {
		return ErrPath
	}
	return root.Rename(source, name)
}
