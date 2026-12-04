package sftp

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	protocol "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func grant() Grant {
	return Grant{ServiceID: "svc", NodeID: "node", Readable: true, Writable: true, DiskBytes: 64, ExpiresAt: time.Now().Add(time.Minute), LeaseSeconds: 20}
}
func TestFilesystemTraversalSecretsAndNetworkProtection(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("TOKEN=hidden"), 0600)
	_ = os.WriteFile(filepath.Join(dir, "server.properties"), []byte("server-port=25565"), 0600)
	f, err := NewFilesystem(dir, grant())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, p := range []string{"../outside", "a/../../outside", "/../outside", "\\outside", "C:/outside", ".env", "archive.zip"} {
		if _, err = f.check(p, false); err == nil {
			t.Fatalf("allowed %s", p)
		}
	}
	if _, err = f.check("server.properties", true); err == nil {
		t.Fatal("managed network writable")
	}
	r := protocol.NewRequest("Put", "/server.properties")
	r.Flags = 2 | 16
	if _, err = f.Filewrite(r); err == nil {
		t.Fatal("protected truncate")
	}
	data, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if string(data) != "server-port=25565" {
		t.Fatal("protected content changed")
	}
}
func TestQuotaAndReadOnly(t *testing.T) {
	f, err := NewFilesystem(t.TempDir(), grant())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := protocol.NewRequest("Put", "/bot.js")
	r.Flags = 2 | 8 | 16
	w, err := f.Filewrite(r)
	if err != nil {
		t.Fatal(err)
	}
	defer w.(io.Closer).Close()
	if _, err = w.WriteAt([]byte("hello"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err = w.WriteAt(make([]byte, 64), 5); err == nil {
		t.Fatal("quota bypass")
	}
	f.grant.Writable = false
	if _, err = w.WriteAt([]byte("x"), 0); err == nil {
		t.Fatal("readonly bypass")
	}
	if _, err = f.Filewrite(r); err == nil {
		t.Fatal("readonly open")
	}
}
func TestOpenWritersCannotBeUnlinkedToHideQuota(t *testing.T) {
	f, err := NewFilesystem(t.TempDir(), grant())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := protocol.NewRequest("Put", "/open.txt")
	r.Flags = 2 | 8
	w, err := f.Filewrite(r)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.WriteAt([]byte("hello"), 0)
	if err = f.Filecmd(protocol.NewRequest("Remove", "/open.txt")); err == nil {
		t.Fatal("open writer unlinked")
	}
	rename := protocol.NewRequest("Rename", "/open.txt")
	rename.Target = "/renamed.txt"
	if err = f.Filecmd(rename); err == nil {
		t.Fatal("open writer renamed")
	}
	w.(io.Closer).Close()
	if err = f.Filecmd(rename); err != nil {
		t.Fatal(err)
	}
}
func TestSensitiveAliasesAndSubdirectories(t *testing.T) {
	f, err := NewFilesystem(t.TempDir(), grant())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, name := range []string{"server.properties", ".npmrc", ".pypirc", ".git/config", ".ssh/authorized_keys", "backups/project.bak", "project.tar.gz", "saved.7z"} {
		if _, err = f.check(name, false); err == nil {
			t.Fatalf("sensitive path allowed: %s", name)
		}
	}
}
func TestSymlinkBoundary(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret"), []byte("outside"), 0600)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip("symlinks require OS permission")
	}
	g := grant()
	g.Secrets = true
	f, err := NewFilesystem(dir, g)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Fileread(protocol.NewRequest("Get", "/link/secret")); err == nil {
		t.Fatal("symlink traversal")
	}
}
func TestProtocolTransfers(t *testing.T) {
	dir := t.TempDir()
	a, b := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- ServeFiles(a, dir, grant()) }()
	client, err := protocol.NewClientPipe(b, b)
	if err != nil {
		t.Fatal(err)
	}
	file, err := client.Create("/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	file.Close()
	data, err := client.Open("/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	read, _ := io.ReadAll(data)
	data.Close()
	if string(read) != "hello" {
		t.Fatal("transfer mismatch")
	}
	if err = client.Symlink("hello.txt", "link"); err == nil {
		t.Fatal("symlink permitted")
	}
	client.Close()
	b.Close()
	a.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("subsystem stuck")
	}
}

type validator struct{ g Grant }

func (v validator) Validate(context.Context, Credentials) (Grant, error) { return v.g, nil }

type backend struct{ called bool }

func (b *backend) Serve(_ context.Context, s io.ReadWriteCloser, _ Grant) error {
	b.called = true
	_, err := s.Write([]byte("sftp"))
	return err
}
func TestSSHRejectsShellAndExec(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	back := &backend{}
	server := &Server{Enabled: true, Signer: signer, Validator: validator{grant()}, Backend: back}
	a, b := net.Pipe()
	go func() { _ = server.Handle(context.Background(), a) }()
	// net.Pipe has no socket buffers; SSH peers both write their banner first.
	buffered := newBufferedConn(b)
	connection, channels, requests, err := ssh.NewClientConn(buffered, "test", &ssh.ClientConfig{User: strings.Repeat("a", 36), Auth: []ssh.AuthMethod{ssh.Password(strings.Repeat("a", 43))}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	client := ssh.NewClient(connection, channels, requests)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err = session.Shell(); err == nil {
		t.Fatal("shell allowed")
	}
	if err = session.Start("id"); err == nil {
		t.Fatal("exec allowed")
	}
	if back.called {
		t.Fatal("backend invoked for shell")
	}
}

// Buffered writes avoid net.Pipe's unbuffered SSH banner deadlock without opening a listener.
type bufferedConn struct {
	net.Conn
	writes chan []byte
	done   chan struct{}
}

func newBufferedConn(c net.Conn) *bufferedConn {
	b := &bufferedConn{Conn: c, writes: make(chan []byte, 16), done: make(chan struct{})}
	go func() {
		defer close(b.done)
		for data := range b.writes {
			if _, err := c.Write(data); err != nil {
				return
			}
		}
	}()
	return b
}
func (b *bufferedConn) Write(p []byte) (int, error) {
	copy := append([]byte(nil), p...)
	select {
	case b.writes <- copy:
		return len(p), nil
	case <-b.done:
		return 0, errors.New("closed")
	}
}
