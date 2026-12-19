package workspacefs

import (
	"archive/zip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"

	"github.com/Tyravex/agent/internal/minecraft"
	"github.com/Tyravex/agent/internal/software"
)

type limitedMetadataReader struct {
	file      *os.File
	remaining int64
}

func (r *limitedMetadataReader) ReadAt(p []byte, offset int64) (int, error) {
	r.remaining -= int64(len(p))
	if r.remaining < 0 {
		return 0, errors.New("SOFTWARE_METADATA_LIMIT")
	}
	return r.file.ReadAt(p, offset)
}
func detectSoftware(root *os.Root) (map[string]any, error) {
	if e := check(root, "server.jar", false, false); e != nil {
		return nil, e
	}
	file, e := root.Open("server.jar")
	if e != nil {
		return nil, e
	}
	defer file.Close()
	info, e := file.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > 512*1048576 {
		return nil, ErrPath
	}
	sum := sha1.New()
	if _, e = io.Copy(sum, io.LimitReader(file, 512*1048576+1)); e != nil {
		return nil, e
	}
	digest := hex.EncodeToString(sum.Sum(nil))
	result := map[string]any{"engine": "custom", "sha1": digest}
	archive, e := zip.NewReader(&limitedMetadataReader{file: file, remaining: 4 * 1048576}, info.Size())
	if e != nil {
		return result, nil
	}
	if len(archive.File) > 20000 {
		return result, nil
	}
	engine := minecraftArchiveEngine(archive)
	// A Vanilla identity still requires the exact official artifact proof in the manager.
	if engine != "vanilla" {
		result["engine"] = engine
	}
	return result, nil
}

func softwareStage(root *os.Root, req Request) (map[string]any, error) {
	if !backupID.MatchString(req.StageID) {
		return nil, ErrPath
	}
	const parent = ".tyravex-software"
	if e := root.Mkdir(parent, 0755); e != nil && !os.IsExist(e) {
		return nil, e
	}
	info, e := root.Lstat(parent)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrPath
	}
	name := path.Join(parent, req.StageID)
	if e = root.Mkdir(name, 0700); e != nil {
		return nil, errors.New("SOFTWARE_STAGE_EXISTS")
	}
	stage, e := root.OpenRoot(name)
	if e != nil {
		return nil, e
	}
	defer stage.Close()
	digest := ""
	if req.SoftwareArtifact != nil {
		digest, e = software.Download(context.Background(), stage, *req.SoftwareArtifact)
		if e == nil {
			e = software.Prepare(stage, *req.SoftwareArtifact)
			logErr := preserveMinecraftInstallerLog(root, stage)
			if e == nil {
				e = logErr
			}
		}
	} else if req.MinecraftArtifact != nil {
		e = minecraft.Download(context.Background(), stage, *req.MinecraftArtifact)
	} else {
		return nil, errors.New("SOFTWARE_ARTIFACT_REQUIRED")
	}
	if e != nil {
		_ = root.RemoveAll(name)
		_ = root.Remove(parent)
		return nil, e
	}
	if e = stageMinecraftRecipe(stage, req.SoftwareArtifact); e != nil {
		return nil, e
	}
	return map[string]any{"staged": true, "sha256": digest}, nil
}
func softwarePublish(root *os.Root, req Request) (map[string]any, error) {
	if !backupID.MatchString(req.StageID) {
		return nil, ErrPath
	}
	source := path.Join(".tyravex-software", req.StageID, "server.jar")
	if e := check(root, source, false, false); e != nil {
		return nil, errors.New("SOFTWARE_STAGE_MISSING")
	}
	info, e := root.Lstat(source)
	if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("SOFTWARE_STAGE_INVALID")
	}
	if req.Args.Target == "RESET" {
		directory, e := root.Open(".")
		if e != nil {
			return nil, e
		}
		entries, e := directory.ReadDir(-1)
		directory.Close()
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			if entry.Name() != ".tyravex-software" {
				if e = root.RemoveAll(entry.Name()); e != nil {
					return nil, e
				}
			}
		}
	}
	if target, targetErr := root.Lstat("server.jar"); targetErr == nil {
		if e = check(root, "server.jar", false, false); e != nil {
			return nil, e
		}
		if !target.Mode().IsRegular() {
			return nil, ErrPath
		}
	} else if !os.IsNotExist(targetErr) {
		return nil, targetErr
	}
	if e = publishMinecraftCompanions(root, req.StageID); e != nil {
		return nil, e
	}
	// Generated loader libraries are published only after the full-volume backup and staging checks.
	libraries := path.Join(".tyravex-software", req.StageID, "libraries")
	if info, err := root.Lstat(libraries); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, ErrPath
		}
		if err = check(root, "libraries", true, true); err != nil {
			return nil, err
		}
		if err = root.RemoveAll("libraries"); err != nil {
			return nil, err
		}
		if err = root.Rename(libraries, "libraries"); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	// Rename replaces a regular JAR atomically on the Linux workspace filesystem.
	// Keep the old JAR in place when publication fails; never unlink it first.
	if e = root.Rename(source, "server.jar"); e != nil {
		if os.IsPermission(e) {
			return nil, errors.New("SOFTWARE_PUBLISH_PERMISSION_DENIED")
		}
		return nil, errors.New("SOFTWARE_PUBLISH_FAILED")
	}
	_ = root.Chown("server.jar", 1000, 1000)
	_ = root.Chmod("server.jar", 0644)
	for name, content := range map[string]string{"eula.txt": "eula=true\n", "server.properties": "server-port=25565\nserver-ip=\nonline-mode=true\nenable-rcon=false\nenable-query=false\n"} {
		if _, e = root.Lstat(name); os.IsNotExist(e) {
			file, e := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if e != nil {
				return nil, e
			}
			_, e = file.WriteString(content)
			_ = file.Chown(1000, 1000)
			closeErr := file.Close()
			if e != nil {
				return nil, e
			}
			if closeErr != nil {
				return nil, closeErr
			}
		}
	}
	_ = root.RemoveAll(path.Join(".tyravex-software", req.StageID))
	_ = root.Remove(".tyravex-software")
	return map[string]any{"published": true}, nil
}
func runSoftware(root, data *os.Root, req Request) (map[string]any, error) {
	switch req.Operation {
	case "software.detect":
		return detectSoftware(root)
	case "software.stage":
		return softwareStage(root, req)
	case "software.publish":
		if req.Args.Target == "RESET" {
			directory, e := data.Open(".")
			if e != nil {
				return nil, e
			}
			entries, e := directory.ReadDir(-1)
			directory.Close()
			if e != nil {
				return nil, e
			}
			for _, entry := range entries {
				if entry.Name() != "project" {
					if e = data.RemoveAll(entry.Name()); e != nil {
						return nil, e
					}
				}
			}
		}
		return softwarePublish(root, req)
	case "software.reset":
		directory, e := data.Open(".")
		if e != nil {
			return nil, e
		}
		entries, e := directory.ReadDir(-1)
		directory.Close()
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			if e = data.RemoveAll(entry.Name()); e != nil {
				return nil, e
			}
		}
		if e = data.Mkdir("project", 0755); e != nil {
			return nil, e
		}
		_ = data.Chown("project", 1000, 1000)
		return map[string]any{"reset": true}, nil
	}
	return nil, errors.New("SOFTWARE_OPERATION_UNSUPPORTED")
}
