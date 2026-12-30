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
	args := []string{"create", "--interactive", "--tty", "--name", name, "--network", "none", "--read-only", "--memory", "32m", "--cpus", "0.1", "--pids-limit", "16", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--label", "dev.tyravex.managed=true", "--label", "dev.tyravex.service=" + id, "--label", "dev.tyravex.node=test-console", "busybox:1.37", "sh", "-c", `while IFS= read -r line; do printf 'RECEIVED:%s\n' "$line"; done`}
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("create test container: %s", out)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_ = exec.CommandContext(cleanup, "docker", "rm", "--force", name).Run()
	}()
	if out, err := exec.CommandContext(ctx, "docker", "start", name).CombinedOutput(); err != nil {
		t.Fatalf("start test container: %v %s", err, out)
	}
	host, err := LocalEngineHost("")
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntimeWithHost(host)
	if err != nil {
		t.Fatal(err)
	}
	var expected []string
	for _, suffix := range []string{"first", "second"} {
		input := "tyravex-stdin-test-" + id + "-" + suffix
		expected = append(expected, "RECEIVED:"+input)
		if err = runtime.RunServiceInput(ctx, name, input); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		received := false
		for time.Now().Before(deadline) {
			out, err := exec.CommandContext(ctx, "docker", "logs", name).CombinedOutput()
			if err == nil && func() bool {
				text := strings.ReplaceAll(string(out), "\r\n", "\n")
				for _, line := range expected {
					if !strings.Contains(text, line+"\n") {
						return false
					}
				}
				return true
			}() {
				received = true
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !received {
			t.Fatal("container stdin did not survive attach/detach for " + suffix + " command")
		}
	}
}
