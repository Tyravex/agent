package workspacefs

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf8"
)

func archiveBase(refs []FileReference) string {
	base := path.Dir(strings.TrimPrefix(refs[0].Path, "/"))
	for _, ref := range refs[1:] {
		name := strings.TrimPrefix(ref.Path, "/")
		for base != "." && name != base && !strings.HasPrefix(name, base+"/") {
			base = path.Dir(base)
		}
	}
	return base
}
func runArchive(root *os.Root, req Request) (map[string]any, error) {
	refs := req.Args.Entries
	if len(refs) == 0 || len(refs) > maxTransferEntries {
		return nil, errors.New("FILE_TRANSFER_LIMIT")
	}
	target, err := clean(req.Args.Target)
	if err != nil || target == "" {
		return nil, ErrPath
	}
	if !strings.HasSuffix(strings.ToLower(target), ".zip") {
		return nil, ErrPath
	}
	entries := []transferEntry{}
	seen := map[string]bool{}
	var size int64
	for _, ref := range refs {
		name, e := clean(ref.Path)
		if e != nil {
			return nil, e
		}
		if e = transferTarget(root, name, target); e != nil {
			return nil, e
		}
		if e = check(root, name, false, false); e != nil {
			return nil, e
		}
		info, e := root.Lstat(name)
		if e != nil || ref.ExpectedRevision == "" || revision(info) != ref.ExpectedRevision {
			return nil, ErrConflict
		}
		items, total, e := collectTransfer(root, name)
		if e != nil {
			return nil, e
		}
		size += total
		for _, item := range items {
			if seen[item.name] {
				return nil, ErrPath
			}
			seen[item.name] = true
			entries = append(entries, item)
		}
	}
	if len(entries) > maxTransferEntries || size > maxTransferBytes {
		return nil, errors.New("FILE_TRANSFER_LIMIT")
	}
	if err = availableSpace(root, size+1024*1024, req.MaxBytes); err != nil {
		return nil, err
	}
	stage := path.Join(path.Dir(target), ".tyravex-archive-"+randomID())
	defer root.Remove(stage)
	out, err := root.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	defer out.Close()
	writer := zip.NewWriter(out)
	base := archiveBase(refs)
	for _, entry := range entries {
		relative := entry.name
		if base != "." {
			relative = strings.TrimPrefix(relative, base+"/")
		}
		header, e := zip.FileInfoHeader(entry.info)
		if e != nil {
			return nil, e
		}
		header.Name = relative
		if entry.info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}
		dest, e := writer.CreateHeader(header)
		if e != nil {
			return nil, e
		}
		if entry.info.IsDir() {
			continue
		}
		if e = check(root, entry.name, false, false); e != nil {
			return nil, e
		}
		input, e := root.Open(entry.name)
		if e != nil {
			return nil, e
		}
		current, e := input.Stat()
		if e != nil || revision(current) != revision(entry.info) {
			input.Close()
			return nil, ErrConflict
		}
		count, e := io.Copy(dest, io.LimitReader(input, entry.info.Size()+1))
		after, statErr := input.Stat()
		input.Close()
		if e != nil {
			return nil, e
		}
		if count != entry.info.Size() || statErr != nil || revision(after) != revision(entry.info) {
			return nil, ErrConflict
		}
	}
	if err = writer.Close(); err != nil {
		return nil, err
	}
	if err = out.Sync(); err != nil {
		return nil, err
	}
	_ = out.Chown(1000, 1000)
	if err = out.Close(); err != nil {
		return nil, err
	}
	if _, e := root.Lstat(target); !os.IsNotExist(e) {
		return nil, ErrConflict
	}
	if err = root.Rename(stage, target); err != nil {
		return nil, err
	}
	return map[string]any{"files": len(entries)}, nil
}
func makeTransferDirs(root *os.Root, name string) error {
	if name == "." || name == "" {
		return nil
	}
	current := ""
	for _, part := range strings.Split(name, "/") {
		current = path.Join(current, part)
		if err := root.Mkdir(current, 0755); err != nil {
			if !os.IsExist(err) {
				return err
			}
			info, e := root.Lstat(current)
			if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return ErrPath
			}
		}
		_ = root.Chown(current, 1000, 1000)
	}
	return nil
}
func runExtract(root *os.Root, req Request, name string) (map[string]any, error) {
	target, err := clean(req.Args.Target)
	if err != nil {
		return nil, err
	}
	if err = transferTarget(root, name, target); err != nil {
		return nil, err
	}
	input, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 100*1024*1024 {
		return nil, errors.New("FILE_TRANSFER_LIMIT")
	}
	if req.Args.ExpectedRevision == "" || revision(info) != req.Args.ExpectedRevision {
		return nil, ErrConflict
	}
	archive, err := zip.NewReader(input, info.Size())
	if err != nil {
		return nil, errors.New("INVALID_ZIP_ARCHIVE")
	}
	if len(archive.File) > maxTransferEntries {
		return nil, errors.New("FILE_TRANSFER_LIMIT")
	}
	var size uint64
	nodes := map[string]bool{}
	seen := map[string]bool{}
	for _, entry := range archive.File {
		relative := strings.TrimSuffix(entry.Name, "/")
		if !utf8.ValidString(relative) || relative == "" || strings.HasPrefix(relative, "/") || strings.Contains(relative, ":") || entry.Flags&1 != 0 {
			return nil, ErrPath
		}
		normalized, e := clean("/" + relative)
		if e != nil || normalized != relative || entry.Mode()&os.ModeSymlink != 0 || (!entry.FileInfo().IsDir() && !entry.Mode().IsRegular()) {
			return nil, ErrPath
		}
		if len(strings.Split(relative, "/")) > 32 {
			return nil, ErrPath
		}
		for current := relative; current != "."; current = path.Dir(current) {
			nodes[strings.ToLower(current)] = true
			if len(nodes) > maxTransferEntries {
				return nil, errors.New("FILE_TRANSFER_LIMIT")
			}
		}
		key := strings.ToLower(relative)
		if seen[key] {
			return nil, ErrConflict
		}
		seen[key] = true
		if entry.UncompressedSize64 > uint64(maxTransferBytes)-size {
			return nil, errors.New("FILE_TRANSFER_LIMIT")
		}
		size += entry.UncompressedSize64
	}
	if err = availableSpace(root, int64(size), req.MaxBytes); err != nil {
		return nil, err
	}
	stage := path.Join(path.Dir(target), ".tyravex-extract-"+randomID())
	if err = root.Mkdir(stage, 0755); err != nil {
		return nil, err
	}
	defer root.RemoveAll(stage)
	_ = root.Chown(stage, 1000, 1000)
	child, err := root.OpenRoot(stage)
	if err != nil {
		return nil, err
	}
	defer child.Close()
	for _, entry := range archive.File {
		relative := strings.TrimSuffix(entry.Name, "/")
		if entry.FileInfo().IsDir() {
			if err = makeTransferDirs(child, relative); err != nil {
				return nil, err
			}
			_ = child.Chown(relative, 1000, 1000)
			continue
		}
		parent := path.Dir(relative)
		if parent != "." {
			if err = makeTransferDirs(child, parent); err != nil {
				return nil, err
			}
			_ = child.Chown(parent, 1000, 1000)
		}
		if err = check(child, relative, true, false); err != nil {
			return nil, err
		}
		source, e := entry.Open()
		if e != nil {
			return nil, e
		}
		dest, e := child.OpenFile(relative, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			source.Close()
			return nil, e
		}
		count, e := io.Copy(dest, io.LimitReader(source, int64(entry.UncompressedSize64)+1))
		source.Close()
		_ = dest.Chown(1000, 1000)
		closeErr := dest.Close()
		if e != nil {
			return nil, errors.New("INVALID_ZIP_ARCHIVE")
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if count != int64(entry.UncompressedSize64) {
			return nil, errors.New("INVALID_ZIP_ARCHIVE")
		}
	}
	current, err := input.Stat()
	if err != nil || revision(current) != req.Args.ExpectedRevision {
		return nil, ErrConflict
	}
	if err = transferTarget(root, name, target); err != nil {
		return nil, err
	}
	if err = root.Rename(stage, target); err != nil {
		return nil, err
	}
	return map[string]any{"files": len(archive.File), "bytes": size}, nil
}
