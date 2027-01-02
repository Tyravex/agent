package steamgames

import (
	"context"
	svencoopRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/svencoop"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSvenCoopInstallationBoundariesLinux(t *testing.T) {
	if os.Getenv("TYRAVEX_SVENCOOP_BOUNDARY_TESTS") != "1" {
		t.Skip("explicit isolated Docker boundary opt-in required")
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "install.py"), []byte(svencoopRuntime.Installer), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("test/svencoop_test.py")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "test.py"), source, 0600); err != nil {
		t.Fatal(err)
	}
	builder, err := svencoopRuntime.BuildFiles.ReadFile("source.py")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "source.py"), builder, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "256m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=128m", "--mount", "type=bind,source="+directory+",target=/test,readonly", "--entrypoint", "python3", RuntimeImage, "-B", "/test/test.py").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Ran 17 tests") || !strings.Contains(string(output), "OK") {
		t.Fatal("SvenCoop boundary regression", err, string(output))
	}
	t.Log("SVENCOOP_INSTALLATION_BOUNDARIES_17_PASS")
}

func TestSvenCoopPinnedContract(t *testing.T) {
	r, ok := Lookup("tyravex.svencoop.server")
	if !ok {
		t.Fatal("Sven Co-op recipe missing")
	}
	script, err := r.InstallScriptForProfile(nil)
	if err != nil || strings.Contains(script, "+app_update") || !strings.Contains(script, "SVENCOOP_INSTALLATION_VERIFIED") {
		t.Fatal("bounded installer required")
	}
	if !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || r.ReadyProbe != "a2s" || r.AppID != 276060 {
		t.Fatal("native terminal or identity contract lost")
	}
}
