package software

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

//go:embed recipes/arclight.json
var arclightRecipeJSON []byte

// Only reviewed loader builds are selectable; Forge 1.0.1 failed native startup acceptance.
func validateArclightArtifact(value Artifact) error {
	var recipe struct{ Profiles []struct{ Artifact Artifact } }
	if json.Unmarshal(arclightRecipeJSON, &recipe) != nil {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	for _, profile := range recipe.Profiles {
		if value == profile.Artifact {
			return nil
		}
	}
	return errors.New("SOFTWARE_ARTIFACT_INVALID")
}

// Bootstrap verified dependencies with upstream --help, without accepting EULA or creating a world.
// This executes only in the existing bounded installer container, never on the agent host.
func prepareArclight(root *os.Root, artifact Artifact) error {
	if err := artifact.Validate(); err != nil {
		return err
	}
	if err := root.Chown("server.jar", 1000, 1000); err != nil {
		return err
	}
	if err := root.Chmod("server.jar", 0644); err != nil {
		return err
	}
	if err := os.Chown(root.Name(), 1000, 1000); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "java", "-XX:MaxRAMPercentage=75.0", "-jar", "server.jar", "--help")
	command.Dir = root.Name()
	command.Env = []string{"PATH=/opt/java/openjdk/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "JAVA_HOME=/opt/java/openjdk", "HOME=" + root.Name(), "LANG=C.UTF-8"}
	log, err := NewInstallerLog(root)
	if err != nil {
		return err
	}
	defer log.Close()
	command.Stdout, command.Stderr = log, log
	isolateInstaller(command)
	if err = command.Run(); err != nil {
		return errors.New("SOFTWARE_INSTALLER_FAILED")
	}
	file, err := root.Open("server.jar")
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != artifact.Bytes {
		return errors.New("SOFTWARE_STAGE_INVALID")
	}
	digest := sha256.New()
	if _, err = io.Copy(digest, io.LimitReader(file, artifact.Bytes+1)); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != artifact.SHA256 {
		return errors.New("SOFTWARE_STAGE_INVALID")
	}
	if _, err = root.Lstat("world"); !os.IsNotExist(err) {
		return errors.New("SOFTWARE_STAGE_INVALID")
	}
	count := 0
	return fs.WalkDir(root.FS(), "libraries", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > 50000 || entry.Type()&os.ModeSymlink != 0 {
			return errors.New("SOFTWARE_STAGE_INVALID")
		}
		mode := os.FileMode(0644)
		if entry.IsDir() {
			mode = 0755
		}
		return root.Chmod(filepath.ToSlash(name), mode)
	})
}
