package workspacefs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"runtime"

	"github.com/Tyravex/agent/internal/software"
)

func verifySpongeForgeFile(root *os.Root, name string, expected software.Artifact) error {
	if err := check(root, name, false, false); err != nil {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != expected.Bytes {
		return ErrPath
	}
	file, err := root.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	count, err := io.Copy(sum, io.LimitReader(file, expected.Bytes+1))
	if err != nil || count != expected.Bytes || hex.EncodeToString(sum.Sum(nil)) != expected.SHA256 {
		return ErrPath
	}
	return nil
}

// Change only the compiled, known-hash core mod. Never replace or delete an owner's different file.
// The manager has already required a stopped service, a verified full-volume backup and a valid plan.
func publishSpongeForgeCompanion(root *os.Root, directory string, artifact software.Artifact) error {
	primary, _ := software.SpongeForgeArtifacts()
	return publishKnownSpongeForgeCompanion(root, directory, artifact, primary)
}

func publishKnownSpongeForgeCompanion(root *os.Root, directory string, artifact, primary software.Artifact) error {
	target := software.SpongeForgeManagedMod
	_, existing := root.Lstat(target)
	if existing != nil && !os.IsNotExist(existing) {
		return existing
	}
	if existing == nil && verifySpongeForgeFile(root, target, primary) != nil {
		return errors.New("SOFTWARE_CONFIG_CHANGED")
	}
	if artifact.Engine != "spongeforge" {
		if existing == nil {
			return root.Remove(target)
		}
		return nil
	}
	source := path.Join(directory, target)
	if err := verifySpongeForgeFile(root, source, primary); err != nil {
		return err
	}
	mkdirErr := root.Mkdir("mods", 0755)
	if mkdirErr != nil && !os.IsExist(mkdirErr) {
		return mkdirErr
	}
	if err := check(root, "mods", false, false); err != nil {
		return err
	}
	info, err := root.Lstat("mods")
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrPath
	}
	// Only a directory created by this publication needs ownership initialization.
	// Sponge creates its plugins subdirectory as the non-root runtime user.
	if mkdirErr == nil && runtime.GOOS != "windows" {
		if err := root.Chown("mods", 1000, 1000); err != nil {
			return err
		}
	}
	if err := root.Rename(source, target); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return root.Chown(target, 1000, 1000)
	}
	return nil
}
