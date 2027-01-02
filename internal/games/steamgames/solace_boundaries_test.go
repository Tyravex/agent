package steamgames

import (
	"context"
	solaceRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/solace"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The explicit opt-in needs the verified native image; it never pulls or starts a game.
func TestSolaceLinuxBoundaries(t *testing.T) {
	if os.Getenv("TYRAVEX_SOLACE_BOUNDARY_TESTS") != "1" {
		t.Skip("explicit isolated Docker boundary opt-in required")
	}
	directory := t.TempDir()
	if err := solaceRuntime.WriteBuildContext(directory); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("test/solace_test.py")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "test.py"), source, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "256m", "--memory-swap", "256m", "--cpus", "1", "--pids-limit", "64", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,nodev,size=128m", "--mount", "type=bind,source="+directory+",target=/tests,readonly", "--entrypoint", "python3", solaceRuntime.Image, "-B", "/tests/test.py").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Ran 31 tests") || !strings.Contains(string(output), "OK") {
		t.Fatal("Solace Linux boundaries failed", err, string(output))
	}
	t.Log("SOLACE_LINUX_BOUNDARIES_31_PASS")
}
