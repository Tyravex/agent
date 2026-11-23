package workspacefs

import (
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"os"
	"time"
)

func readChunk(root *os.Root, req Request, name string) (map[string]any, error) {
	if name == "" || req.Args.Offset < 0 {
		return nil, ErrPath
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrPath
	}
	if req.Args.ExpectedRevision != "" && revision(info) != req.Args.ExpectedRevision {
		return nil, ErrConflict
	}
	if req.Args.Offset > info.Size() {
		return nil, ErrConflict
	}
	if _, err = file.Seek(req.Args.Offset, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	after, err := file.Stat()
	if err != nil || revision(after) != revision(info) {
		return nil, ErrConflict
	}
	return map[string]any{"contentBase64": base64.StdEncoding.EncodeToString(data), "eof": req.Args.Offset+int64(len(data)) >= info.Size(), "bytes": info.Size(), "revision": revision(info)}, nil
}
func listTree(root *os.Root, name string) (map[string]any, error) {
	entries := []Entry{}
	err := fs.WalkDir(root.FS(), nameOrDot(name), func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if current == nameOrDot(name) {
			return nil
		}
		info, err := root.Lstat(current)
		if err != nil {
			return err
		}
		kind := "file"
		if info.IsDir() {
			kind = "folder"
		}
		entries = append(entries, Entry{Name: entry.Name(), Path: "/" + current, Kind: kind, Bytes: info.Size(), Modified: info.ModTime().UTC().Format(time.RFC3339), Revision: revision(info), Symlink: info.Mode()&os.ModeSymlink != 0})
		if len(entries) > 10000 {
			return errors.New("DIRECTORY_TOO_LARGE")
		}
		return nil
	})
	return map[string]any{"entries": entries}, err
}
