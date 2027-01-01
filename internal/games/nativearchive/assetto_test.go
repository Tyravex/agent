package nativearchive

import (
	_ "embed"
	assettoRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/assetto"
	"os"
	"os/exec"
	"strings"
	"testing"
)

//go:embed test/assetto_test.py
var assettoBoundaryTests string

func TestAssettoCompiledRuntimeBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.assetto.server")
	if !ok || r.ID != "assetto-server" || !r.Init || r.ConsoleInput || len(r.Ports) != 3 || r.LastPort() != 65534 || r.StopSignal != "SIGINT" || r.StopCommand != "" {
		t.Fatal("wrong managed AssettoServer contract")
	}
	for _, mode := range []string{"FREEROAM", "AI"} {
		if _, err := r.Environment(map[string]string{"ASSETTO_MODE": mode}); err != nil {
			t.Fatal(err)
		}
	}
	for _, values := range []map[string]string{{"SERVER_NAME": "a;quit"}, {"TRACK_NAME": "../outside"}, {"TRACK_LAYOUT": "a/b"}, {"JOIN_PASSWORD": "short"}, {"MAX_PLAYERS": "65"}, {"ASSETTO_MODE": "unknown"}, {"PORT": "1234"}, {"LD_LIBRARY_PATH": "/tmp"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unreviewed environment")
		}
	}
	script := LauncherFor(r)
	if !strings.Contains(script, "configure_assetto") || strings.Contains(script, "def supervise_dmp(") {
		t.Fatal("wrong selected configuration")
	}
	for _, name := range []string{"source.py", "identity.json", "locks.json", "test-locks.json"} {
		if _, err := assettoRuntime.BuildFiles.ReadFile(name); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(assettoRuntime.Installer, "NATIVE_ARCHIVE_EXISTING_PROJECT") {
		t.Fatal("existing data must be protected")
	}
}
func TestAssettoConfigurationBoundary(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Linux descriptor tests are opt-in")
	}
	script := strings.Split(LauncherFor(Recipe{ID: "assetto-server"}), "if __name__ == ")[0] + "\n" + assettoBoundaryTests
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "64", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--entrypoint", "python3", RuntimeImage, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ASSETTO_CONFIGURATION_BOUNDARY_PASS 25") {
		t.Fatalf("Assetto boundary failed: %v %s", err, out)
	}
}
