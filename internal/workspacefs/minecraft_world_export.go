package workspacefs

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
)

type minecraftLimitedWriter struct {
	file      *os.File
	remaining int64
}

func (w *minecraftLimitedWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, errors.New("SERVICE_DISK_LIMIT")
	}
	n, e := w.file.Write(data)
	w.remaining -= int64(n)
	return n, e
}
func exportMinecraftWorld(root *os.Root, world minecraftWorld, limit int64) (map[string]any, error) {
	if e := availableSpace(root, world.Bytes+1048576, limit); e != nil {
		return nil, e
	}
	const directory = ".tyravex-world-exports"
	if e := root.Mkdir(directory, 0755); e != nil && !os.IsExist(e) {
		return nil, e
	}
	if e := check(root, directory, false, false); e != nil {
		return nil, e
	}
	_ = root.Chown(directory, 1000, 1000)
	target := path.Join(directory, randomID()+".zip")
	file, e := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return nil, e
	}
	success := false
	defer func() {
		file.Close()
		if !success {
			_ = root.Remove(target)
		}
	}()
	archive := zip.NewWriter(&minecraftLimitedWriter{file: file, remaining: world.Bytes + 1048576})
	for _, source := range mcWorldPaths(world) {
		_, e = mcWalk(root, source, func(name string, info fs.FileInfo) error {
			if info.IsDir() {
				return nil
			}
			if e := check(root, name, false, false); e != nil {
				return e
			}
			header, e := zip.FileInfoHeader(info)
			if e != nil {
				return e
			}
			header.Name = name
			header.Method = zip.Deflate
			output, e := archive.CreateHeader(header)
			if e != nil {
				return e
			}
			input, e := root.Open(name)
			if e != nil {
				return e
			}
			defer input.Close()
			n, e := io.Copy(output, io.LimitReader(input, info.Size()+1))
			if e != nil {
				return e
			}
			if n != info.Size() {
				return ErrConflict
			}
			return nil
		})
		if e != nil {
			archive.Close()
			return nil, e
		}
	}
	if e = archive.Close(); e != nil {
		return nil, e
	}
	if e = file.Sync(); e != nil {
		return nil, e
	}
	_ = file.Chown(1000, 1000)
	_ = file.Chmod(0644)
	if e = file.Close(); e != nil {
		return nil, e
	}
	success = true
	return map[string]any{"downloadPath": "/" + target, "filename": world.Name + ".zip"}, nil
}
