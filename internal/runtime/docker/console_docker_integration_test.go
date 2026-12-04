package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDockerServiceConsoleInput(t *testing.T) {
	if os.Getenv("TYRAVEX_CONSOLE_DOCKER_TEST") != "1" {
		t.Skip("explicit isolated Docker test opt-in required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	id := "console-test-" + hex.EncodeToString(b)
	name := "tyravex-" + id
	args := []string{"run", "--detach", "--interactive", "--name", name, "--network", "none", "--read-only", "--memory", "32m", "--cpus", "0.1", "--pids-limit", "16", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--label", "dev.tyravex.managed=true", "--label", "dev.tyravex.service=" + id, "--label", "dev.tyravex.node=test-console", "busybox:1.37", "cat"}
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("create test container: %s", out)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_ = exec.CommandContext(cleanup, "docker", "rm", "--force", name).Run()
	}()
	host, err := LocalEngineHost("")
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntimeWithHost(host)
	if err != nil {
		t.Fatal(err)
	}
	input := "tyravex-stdin-test-" + id
	if err = runtime.RunServiceInput(ctx, name, input); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "logs", name).CombinedOutput()
		if err == nil && strings.TrimSpace(string(out)) == input {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("container stdin did not receive the exact command")
}
