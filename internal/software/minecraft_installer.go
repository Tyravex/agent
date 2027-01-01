package software

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Installers execute only in a resource-limited helper container, never on the agent host.
// The official JAR is verified before execution; arguments are owned by this package.
func Prepare(root *os.Root, artifact Artifact) error {
	if err := artifact.Validate(); err != nil {
		return err
	}
	if artifact.Engine == "arclight" {
		return prepareArclight(root, artifact)
	}
	if artifact.Engine != "spigot" && artifact.Engine != "forge" && artifact.Engine != "neoforge" && artifact.Engine != "quilt" {
		return nil
	}
	if err := root.Rename("server.jar", "installer.jar"); err != nil {
		return err
	}
	if err := root.Chown("installer.jar", 1000, 1000); err != nil {
		return err
	}
	if err := root.Chmod("installer.jar", 0644); err != nil {
		return err
	}
	if err := os.Chown(root.Name(), 1000, 1000); err != nil {
		return err
	}
	args := []string{"-XX:MaxRAMPercentage=75.0", "-jar", "installer.jar", "--installServer"}
	if artifact.Engine == "spigot" {
		args = []string{"-XX:MaxRAMPercentage=75.0", "-jar", "installer.jar", "--rev", artifact.GameVersion, "--compile", "spigot", "--output-dir", ".", "--final-name", "server.jar"}
	}
	if artifact.Engine == "quilt" {
		args = []string{"-XX:MaxRAMPercentage=75.0", "-jar", "installer.jar", "install", "server", artifact.GameVersion, artifact.Version, "--download-server", "--install-dir=" + root.Name()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "java", args...)
	command.Dir = root.Name()
	command.Env = []string{"PATH=/opt/java/openjdk/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "JAVA_HOME=/opt/java/openjdk", "HOME=" + root.Name(), "LANG=C.UTF-8", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0"}
	log, err := NewInstallerLog(root)
	if err != nil {
		return err
	}
	defer log.Close()
	command.Stdout = log
	command.Stderr = log
	isolateInstaller(command)
	// Compiler output may contain unbounded upstream diagnostics. Return a stable code, not raw logs.
	if err := command.Run(); err != nil {
		return errors.New("SOFTWARE_INSTALLER_FAILED")
	}
	if artifact.Engine == "quilt" {
		corrupt, err := quiltCorruptLibraries(root)
		if err != nil {
			return errors.New("SOFTWARE_STAGE_INVALID")
		}
		if len(corrupt) > 0 {
			// Retry this verified installer once after removing only its corrupt, regular library files.
			for _, name := range corrupt {
				if err := root.Remove(name); err != nil {
					return err
				}
			}
			retry := exec.CommandContext(ctx, "java", args...)
			retry.Dir, retry.Env, retry.Stdout, retry.Stderr = command.Dir, command.Env, log, log
			isolateInstaller(retry)
			if err := retry.Run(); err != nil {
				return errors.New("SOFTWARE_INSTALLER_FAILED")
			}
		}
		return finalizeQuiltStage(root)
	}
	if artifact.Engine == "spigot" {
		info, err := root.Lstat("server.jar")
		if err != nil || !info.Mode().IsRegular() || info.Size() < 1 {
			return errors.New("SOFTWARE_STAGE_INVALID")
		}
	} else {
		// Keep the verified installer as a metadata marker; the runtime uses the generated argument file.
		if err := root.Rename("installer.jar", "server.jar"); err != nil {
			return err
		}
		info, err := root.Lstat(artifact.ArgumentsFile())
		if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 65536 {
			return errors.New("SOFTWARE_STAGE_INVALID")
		}
		if err := fs.WalkDir(root.FS(), "libraries", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return errors.New("SOFTWARE_STAGE_INVALID")
			}
			if entry.IsDir() {
				return root.Chmod(filepath.ToSlash(name), 0755)
			}
			return root.Chmod(filepath.ToSlash(name), 0644)
		}); err != nil {
			return err
		}
	}
	return root.Chmod("server.jar", 0644)
}
