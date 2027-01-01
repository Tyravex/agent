package nativearchive

import (
	_ "embed"
	dmpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/dmp"
	"os"
	"os/exec"
	"strings"
	"testing"
)

//go:embed test/dmp_test.py
var dmpBoundaryTests string

func TestDMPCompiledRuntimeBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.kerbal.darkmultiplayer")
	if !ok || r.ID != "dmp" || !r.Init || !r.ConsoleInput || r.DotnetMajor != 10 || r.StopCommand != "/shutdown" || r.LastPort() != 65535 || len(r.Ports) != 2 || r.Ports[0].Protocol != "tcp" || r.Ports[1].Protocol != "udp" || r.Ports[1].HostOffset != 0 {
		t.Fatal("wrong managed DMP contract")
	}
	for _, mode := range []string{"SANDBOX", "SCIENCE", "CAREER"} {
		if _, err := r.Environment(map[string]string{"GAME_MODE": mode}); err != nil {
			t.Fatal(err)
		}
	}
	for _, values := range []map[string]string{{"SERVER_NAME": "a;quit"}, {"SERVER_NAME": ""}, {"MAX_PLAYERS": "33"}, {"GAME_MODE": "UNKNOWN"}, {"PORT": "1234"}, {"DOTNET_ROOT": "/tmp"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unreviewed environment")
		}
	}
	script := LauncherFor(r)
	if !strings.Contains(script, "configure_dmp") || !strings.Contains(script, `signal_command=b"/shutdown"`) || strings.Contains(script, "def supervise_clusterio(") {
		t.Fatal("wrong selected DMP configuration")
	}
	for _, name := range []string{"source.py", "identity.json", "patches.json", "boundary.cs", "boundary.csproj"} {
		if _, err := dmpRuntime.BuildFiles.ReadFile(name); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(dmpRuntime.Installer, "NATIVE_ARCHIVE_EXISTING_PROJECT") {
		t.Fatal("existing data must be protected")
	}
}
func TestDMPConfigurationBoundary(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Linux descriptor tests are opt-in")
	}
	script := strings.Split(LauncherFor(Recipe{ID: "dmp"}), "if __name__ == ")[0] + "\n" + dmpBoundaryTests
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "64", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--entrypoint", "python3", RuntimeImage, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "DMP_CONFIGURATION_BOUNDARY_PASS") {
		t.Fatalf("DMP boundary failed: %v %s", err, out)
	}
}
