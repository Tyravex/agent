package workspacefs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

const maxTransferEntries = 1000
const maxTransferBytes int64 = 200 * 1024 * 1024

type FileReference struct {
	Path             string `json:"path"`
	ExpectedRevision string `json:"expectedRevision"`
}
type transferEntry struct {
	name string
	info fs.FileInfo
}

func collectTransfer(root *os.Root, name string) ([]transferEntry, int64, error) {
	entries := []transferEntry{}
	var size int64
	err := fs.WalkDir(root.FS(), name, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return ErrPath
		}
		info, err := root.Lstat(current)
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return ErrPath
		}
		entries = append(entries, transferEntry{current, info})
		if !info.IsDir() {
			size += info.Size()
		}
		if len(entries) > maxTransferEntries || size > maxTransferBytes {
			return errors.New("FILE_TRANSFER_LIMIT")
		}
		return nil
	})
	return entries, size, err
}
func transferTarget(root *os.Root, source, target string) error {
	if source == "" || target == "" || target == source || strings.HasPrefix(target, source+"/") {
		return ErrPath
	}
	if err := check(root, target, true, false); err != nil {
		return err
	}
	if _, err := root.Lstat(target); !os.IsNotExist(err) {
		return ErrConflict
	}
	return nil
}
func availableSpace(root *os.Root, additional, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = maxTransferBytes
	}
	var total int64
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !entry.IsDir() {
			info, e := entry.Info()
			if e != nil {
				return e
			}
			total += info.Size()
			if total > maxBytes-additional {
				return errors.New("SERVICE_DISK_LIMIT")
			}
		}
		return nil
	})
	return err
}
func copyTransferFile(root, dest *os.Root, source, target string, expected fs.FileInfo) (err error) {
	if err = check(root, source, false, false); err != nil {
		return err
	}
	input, err := root.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	current, err := input.Stat()
	if err != nil || !current.Mode().IsRegular() || revision(current) != revision(expected) {
		return ErrConflict
	}
	output, err := dest.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		closeErr := output.Close()
		if err == nil {
			err = closeErr
		}
	}()
	count, err := io.Copy(output, io.LimitReader(input, expected.Size()+1))
	if err != nil {
		return err
	}
	if count != expected.Size() {
		return ErrConflict
	}
	current, err = input.Stat()
	if err != nil || revision(current) != revision(expected) {
		return ErrConflict
	}
	_ = output.Chmod(expected.Mode().Perm())
	_ = output.Chown(1000, 1000)
	return output.Sync()
}
func runCopy(root *os.Root, req Request, name string) (map[string]any, error) {
	target, err := clean(req.Args.Target)
	if err != nil {
		return nil, err
	}
	if err = transferTarget(root, name, target); err != nil {
		return nil, err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if req.Args.ExpectedRevision == "" || req.Args.ExpectedRevision != revision(info) {
		return nil, ErrConflict
	}
	entries, size, err := collectTransfer(root, name)
	if err != nil {
		return nil, err
	}
	if err = availableSpace(root, size, req.MaxBytes); err != nil {
		return nil, err
	}
	stage := path.Join(path.Dir(target), ".tyravex-transfer-"+randomID())
	defer root.RemoveAll(stage)
	if !info.IsDir() {
		if err = copyTransferFile(root, root, name, stage, info); err != nil {
			return nil, err
		}
	} else {
		if err = root.Mkdir(stage, 0755); err != nil {
			return nil, err
		}
		_ = root.Chown(stage, 1000, 1000)
		child, err := root.OpenRoot(stage)
		if err != nil {
			return nil, err
		}
		defer child.Close()
		for _, entry := range entries {
			relative := strings.TrimPrefix(entry.name, name+"/")
			if entry.name == name {
				continue
			}
			if entry.info.IsDir() {
				if err = makeTransferDirs(child, relative); err == nil {
					_ = child.Chown(relative, 1000, 1000)
				}
			} else {
				err = copyTransferFile(root, child, entry.name, relative, entry.info)
			}
			if err != nil {
				return nil, err
			}
		}
	}
	if err = normalizeMinecraftTransfer(root, req, stage, target); err != nil {
		return nil, err
	}
	if current, e := root.Lstat(name); e != nil || revision(current) != req.Args.ExpectedRevision {
		return nil, ErrConflict
	}
	if err = transferTarget(root, name, target); err != nil {
		return nil, err
	}
	if err = root.Rename(stage, target); err != nil {
		return nil, err
	}
	return map[string]any{"files": len(entries), "bytes": size}, nil
}
