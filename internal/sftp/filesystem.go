// Package sftp provides an isolated SFTP subsystem; it never provides an SSH shell.
package sftp

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	protocol "github.com/pkg/sftp"
)

type Grant struct {
	ServiceID    string    `json:"serviceId"`
	NodeID       string    `json:"nodeId"`
	Readable     bool      `json:"readable"`
	Writable     bool      `json:"writable"`
	Secrets      bool      `json:"secrets"`
	DiskBytes    int64     `json:"diskBytes"`
	ExpiresAt    time.Time `json:"expiresAt"`
	LeaseSeconds int       `json:"leaseSeconds"`
}
type Filesystem struct {
	root    *os.Root
	grant   Grant
	mu      sync.Mutex
	writers map[string]int
}

func NewFilesystem(directory string, grant Grant) (*Filesystem, error) {
	if !grant.Readable || grant.DiskBytes < 1 || grant.ExpiresAt.Before(time.Now()) {
		return nil, os.ErrPermission
	}
	r, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	return &Filesystem{root: r, grant: grant}, nil
}
func (f *Filesystem) Close() error { return f.root.Close() }
func sensitive(p string) bool {
	for _, part := range strings.Split(strings.ToLower(p), "/") {
		if strings.HasPrefix(part, ".env") || strings.Contains(part, "secret") || strings.Contains(part, "credential") || strings.Contains(part, "token") || part == ".ssh" || part == ".git" || part == ".npmrc" || part == ".pypirc" || part == "server.properties" || strings.HasPrefix(part, "id_rsa") || strings.HasPrefix(part, "id_ed25519") {
			return true
		}
	}
	lower := strings.ToLower(p)
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".zip", ".gz", ".tar", ".7z", ".rar", ".bz2", ".xz", ".zst", ".tgz", ".bak", ".backup", ".db", ".sqlite", ".log"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
func protected(p string) bool {
	for _, part := range strings.Split(strings.ToLower(p), "/") {
		if part == "server.properties" || part == "eula.txt" || strings.HasPrefix(part, ".tyravex") || strings.HasPrefix(part, "tyravex-managed") {
			return true
		}
	}
	return false
}
func (f *Filesystem) check(raw string, write bool) (string, error) {
	if time.Now().After(f.grant.ExpiresAt) || !f.grant.Readable || (write && !f.grant.Writable) {
		return "", os.ErrPermission
	}
	if strings.ContainsAny(raw, "\\\x00:") || len(raw) > 2048 {
		return "", os.ErrPermission
	}
	raw = strings.TrimPrefix(raw, "/")
	for _, p := range strings.Split(raw, "/") {
		if p == ".." {
			return "", os.ErrPermission
		}
	}
	p := path.Clean(raw)
	if p == "" {
		p = "."
	}
	if !f.grant.Secrets && sensitive(p) {
		return "", os.ErrPermission
	}
	if write && protected(p) {
		return "", os.ErrPermission
	}
	current := ""
	for _, part := range strings.Split(p, "/") {
		if current == "" {
			current = part
		} else {
			current += "/" + part
		}
		i, err := f.root.Lstat(current)
		if os.IsNotExist(err) {
			break
		}
		if err != nil || i.Mode()&os.ModeSymlink != 0 {
			return "", os.ErrPermission
		}
	}
	return p, nil
}
func (f *Filesystem) Fileread(r *protocol.Request) (io.ReaderAt, error) {
	p, err := f.check(r.Filepath, false)
	if err != nil {
		return nil, err
	}
	before, err := f.root.Lstat(p)
	if err != nil || !before.Mode().IsRegular() {
		return nil, os.ErrPermission
	}
	h, err := f.root.Open(p)
	if err != nil {
		return nil, err
	}
	after, err := h.Stat()
	if err != nil || !os.SameFile(before, after) {
		h.Close()
		return nil, os.ErrPermission
	}
	return &reader{File: h, f: f}, nil
}

type reader struct {
	*os.File
	f *Filesystem
}

func (r *reader) ReadAt(p []byte, o int64) (int, error) {
	if time.Now().After(r.f.grant.ExpiresAt) {
		return 0, os.ErrPermission
	}
	return r.File.ReadAt(p, o)
}
func (f *Filesystem) Filewrite(r *protocol.Request) (io.WriterAt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, err := f.check(r.Filepath, true)
	if err != nil {
		return nil, err
	}
	if p == "." {
		return nil, os.ErrPermission
	}
	before, err := f.root.Lstat(p)
	flags := r.Pflags()
	mode := os.O_WRONLY
	if os.IsNotExist(err) {
		if !flags.Creat {
			return nil, os.ErrNotExist
		}
		mode |= os.O_CREATE | os.O_EXCL
	} else if err != nil || !before.Mode().IsRegular() {
		return nil, os.ErrPermission
	} else if flags.Excl && flags.Creat {
		return nil, os.ErrExist
	}
	h, err := f.root.OpenFile(p, mode, 0600)
	if err != nil {
		return nil, err
	}
	after, err := h.Stat()
	if err != nil || (before != nil && !os.SameFile(before, after)) {
		h.Close()
		return nil, os.ErrPermission
	}
	if flags.Trunc {
		if err = h.Truncate(0); err != nil {
			h.Close()
			return nil, err
		}
	}
	if f.writers == nil {
		f.writers = map[string]int{}
	}
	f.writers[p]++
	return &writer{File: h, f: f, name: p}, nil
}

type writer struct {
	*os.File
	f          *Filesystem
	name       string
	once       sync.Once
	closeError error
}

func (w *writer) Close() error {
	w.once.Do(func() {
		w.f.mu.Lock()
		defer w.f.mu.Unlock()
		w.closeError = w.File.Close()
		w.f.writers[w.name]--
		if w.f.writers[w.name] == 0 {
			delete(w.f.writers, w.name)
		}
	})
	return w.closeError
}
func (w *writer) WriteAt(data []byte, offset int64) (int, error) {
	w.f.mu.Lock()
	defer w.f.mu.Unlock()
	if !w.f.grant.Writable || time.Now().After(w.f.grant.ExpiresAt) || offset < 0 || len(data) > 1024*1024 {
		return 0, os.ErrPermission
	}
	i, err := w.File.Stat()
	if err != nil {
		return 0, err
	}
	end := offset + int64(len(data))
	if end < offset || end > w.f.grant.DiskBytes {
		return 0, errors.New("SFTP disk quota exceeded")
	}
	growth := end - i.Size()
	if growth < 0 {
		growth = 0
	}
	used, err := w.f.usage()
	if err != nil {
		return 0, err
	}
	if used+growth > w.f.grant.DiskBytes {
		return 0, errors.New("SFTP disk quota exceeded")
	}
	return w.File.WriteAt(data, offset)
}
func (f *Filesystem) usage() (int64, error) {
	var used int64
	entries := 0
	err := fs.WalkDir(f.root.FS(), ".", func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		entries++
		if entries > 1000000 {
			return errors.New("SFTP filesystem budget exceeded")
		}
		if e.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !e.IsDir() {
			i, err := e.Info()
			if err != nil {
				return err
			}
			used += i.Size()
		}
		return nil
	})
	return used, err
}
func (f *Filesystem) Filecmd(r *protocol.Request) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, err := f.check(r.Filepath, true)
	if err != nil || p == "." || f.writers[p] > 0 {
		return os.ErrPermission
	}
	switch r.Method {
	case "Mkdir":
		return f.root.Mkdir(p, 0700)
	case "Remove", "Rmdir":
		i, err := f.root.Lstat(p)
		if err != nil {
			return err
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return os.ErrPermission
		}
		return f.root.Remove(p)
	case "Rename":
		target, err := f.check(r.Target, true)
		if err != nil {
			return err
		}
		i, err := f.root.Lstat(p)
		if err != nil {
			return err
		}
		if !i.Mode().IsRegular() {
			return os.ErrPermission
		}
		if _, err = f.root.Lstat(target); err == nil {
			return os.ErrExist
		}
		return f.root.Rename(p, target)
	// Chown, chmod, links, recursive deletion and truncation through Setstat are deliberately unavailable.
	default:
		return protocol.ErrSSHFxOpUnsupported
	}
}

type listing []os.FileInfo

func (l listing) ListAt(out []os.FileInfo, offset int64) (int, error) {
	if offset < 0 || offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(out, l[offset:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}
func (f *Filesystem) Filelist(r *protocol.Request) (protocol.ListerAt, error) {
	p, err := f.check(r.Filepath, false)
	if err != nil {
		return nil, err
	}
	if r.Method == "Stat" || r.Method == "Lstat" {
		i, err := f.root.Lstat(p)
		if err != nil {
			return nil, err
		}
		return listing{i}, nil
	}
	if r.Method != "List" {
		return nil, protocol.ErrSSHFxOpUnsupported
	}
	h, err := f.root.Open(p)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	entries, err := h.ReadDir(100001)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if len(entries) > 100000 {
		return nil, errors.New("SFTP directory budget exceeded")
	}
	out := listing{}
	for _, e := range entries {
		if _, err = f.check(path.Join(p, e.Name()), false); err != nil {
			continue
		}
		i, err := e.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, nil
}
func ServeFiles(stream io.ReadWriteCloser, directory string, grant Grant) error {
	f, err := NewFilesystem(directory, grant)
	if err != nil {
		return err
	}
	defer f.Close()
	server := protocol.NewRequestServer(stream, protocol.Handlers{FileGet: f, FilePut: f, FileCmd: f, FileList: f})
	defer server.Close()
	return server.Serve()
}
