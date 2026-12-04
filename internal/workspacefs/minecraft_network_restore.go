package workspacefs

import (
	"archive/tar"
	"compress/gzip"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"io"
	"os"
	"path"
	"strings"
)

type minecraftRestorePolicy struct {
	directory string
	controls  map[string]string
}

func newMinecraftRestorePolicy(root *os.Root, req Request) (*minecraftRestorePolicy, error) {
	if !req.ManagedMinecraft {
		return nil, nil
	}
	p := &minecraftRestorePolicy{controls: map[string]string{}}
	if req.FullVolume {
		p.directory = path.Join("project", req.ProjectDirectory)
		if p.directory != "project" && !strings.HasPrefix(p.directory, "project/") {
			return nil, ErrPath
		}
	}
	config, err := p.open(root)
	if err != nil {
		return nil, err
	}
	defer config.Close()
	p.controls, err = minecraftControls(config)
	return p, err
}

func (p *minecraftRestorePolicy) open(root *os.Root) (*os.Root, error) {
	directory := p.directory
	if directory == "" {
		directory = "."
	}
	if err := check(root, directory, false, false); err != nil {
		return nil, err
	}
	return root.OpenRoot(directory)
}

// Validate protected contents before the existing restore removes any file.
func (p *minecraftRestorePolicy) validate(backups *os.Root, entry Backup) error {
	if p == nil {
		return nil
	}
	file, err := backups.Open(entry.ID + ".tar.gz")
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	archive := tar.NewReader(compressed)
	configPath := path.Join(p.directory, "server.properties")
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Name != configPath {
			if strings.HasPrefix(configPath, header.Name+"/") && header.Typeflag != tar.TypeDir {
				return ErrPath
			}
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Size > 65536 {
			return ErrPath
		}
		data, err := io.ReadAll(io.LimitReader(archive, 65537))
		if err != nil {
			return err
		}
		if _, err = mc.NormalizeNetwork(data, p.controls); err != nil {
			return err
		}
	}
}

func (p *minecraftRestorePolicy) apply(root *os.Root) error {
	if p == nil {
		return nil
	}
	config, err := p.open(root)
	if err != nil {
		return err
	}
	defer config.Close()
	if err = check(config, "server.properties", true, false); err != nil {
		return err
	}
	data, err := smallMinecraftFile(config, "server.properties")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next, err := mc.NormalizeNetwork(data, p.controls)
	if err != nil {
		return err
	}
	return mcAtomic(config, "server.properties", next)
}
