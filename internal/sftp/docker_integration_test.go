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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type revocableValidator struct {
	revoked atomic.Bool
	g       Grant
}

func (v *revocableValidator) Validate(_ context.Context, c Credentials) (Grant, error) {
	if v.revoked.Load() || c.ID != "11111111-1111-4111-8111-111111111111" || c.Password != strings.Repeat("a", 43) {
		return Grant{}, errors.New("revoked")
	}
	return v.g, nil
}
func TestDockerIsolatedSFTPAndRevocation(t *testing.T) {
	if os.Getenv("TYRAVEX_SFTP_DOCKER_TEST") != "1" {
		t.Skip("explicit isolated Docker test opt-in required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "docker", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated Docker setup failed (%s): %s", args[0], string(out))
		}
		return strings.TrimSpace(string(out))
	}
	architecture := run("info", "--format", "{{.Architecture}}")
	goarch := "amd64"
	if architecture == "aarch64" || architecture == "arm64" {
		goarch = "arm64"
	}
	temporary := t.TempDir()
	helper := filepath.Join(temporary, "sftp-helper")
	_, source, _, _ := runtime.Caller(0)
	agentRoot := filepath.Clean(filepath.Join(filepath.Dir(source), "..", ".."))
	build := exec.CommandContext(ctx, "go", "build", "-o", helper, "./cmd/sftp-helper")
	build.Dir = agentRoot
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+goarch, "CGO_ENABLED=0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("helper build failed: %s", output)
	}
	volume := "tyravex-sftp-test-" + strings.ReplaceAll(leaseID(), "-", "")
	run("volume", "create", "--label", "tyravex.test=sftp", volume)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		_ = exec.CommandContext(cleanup, "docker", "volume", "rm", volume).Run()
	}()
	run("run", "--rm", "--network", "none", "--mount", "type=volume,source="+volume+",target=/data", "busybox:1.37", "sh", "-c", "printf 'TOKEN=test-only' > /data/.env; printf 'server-port=25565' > /data/server.properties; ln -s /etc/passwd /data/escape-link; ln -s .env /data/public.txt; chown -R 1000:1000 /data")
	g := grant()
	g.DiskBytes = 1024 * 1024
	g.ExpiresAt = time.Now().Add(time.Minute)
	validation := &revocableValidator{g: g}
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	backend := &DockerBackend{HelperPath: helper, Image: "busybox:1.37", Check: func(_ context.Context, _ Grant) (string, func(), error) { return volume, func() {}, nil }}
	server := &Server{Enabled: true, Signer: signer, Validator: validation, Backend: backend}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		done <- server.Handle(ctx, conn)
	}()
	client, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{User: "11111111-1111-4111-8111-111111111111", Auth: []ssh.AuthMethod{ssh.Password(strings.Repeat("a", 43))}, HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	files, err := protocol.NewClient(client)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	file, err := files.Create("/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte("isolated SFTP transfer")); err != nil {
		t.Fatal(err)
	}
	file.Close()
	file, err = files.Open("/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	contents, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(contents) != "isolated SFTP transfer" {
		t.Fatal("transfer mismatch")
	}
	if _, err = files.Open("/.env"); err == nil {
		t.Fatal("secret read allowed")
	}
	if _, err = files.Open("/server.properties"); err == nil {
		t.Fatal("RCON secret read allowed")
	}
	if _, err = files.Create("/server.properties"); err == nil {
		t.Fatal("protected port write allowed")
	}
	if _, err = files.Open("/escape-link"); err == nil {
		t.Fatal("outside symlink read allowed")
	}
	if _, err = files.Open("/public.txt"); err == nil {
		t.Fatal("secret alias symlink read allowed")
	}
	if _, err = files.Create("/public.txt"); err == nil {
		t.Fatal("secret alias symlink write allowed")
	}
	file, err = files.Create("/held.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte("held writer")); err != nil {
		t.Fatal(err)
	}
	if err = files.Remove("/held.txt"); err == nil {
		t.Fatal("open writer unlinked to bypass quota")
	}
	file.Close()
	if err = files.Remove("/held.txt"); err != nil {
		t.Fatal(err)
	}
	file, err = files.Create("/large.dat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write(make([]byte, 1024*1024+1)); err == nil {
		t.Fatal("quota bypass")
	}
	file.Close()
	validation.revoked.Store(true)
	deadline := time.Now().Add(16 * time.Second)
	revoked := false
	for time.Now().Before(deadline) {
		if _, err = files.Stat("/hello.txt"); err != nil {
			revoked = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !revoked {
		t.Fatal("revoked credential retained access")
	}
	files.Close()
	client.Close()
	select {
	case <-done:
	case <-time.After(12 * time.Second):
		t.Fatal("helper did not stop after revocation")
	}
	if got := run("run", "--rm", "--network", "none", "--mount", "type=volume,source="+volume+",target=/data,readonly", "busybox:1.37", "cat", "/data/server.properties"); got != "server-port=25565" {
		t.Fatal("protected settings changed")
	}
}
