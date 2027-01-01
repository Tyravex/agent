package steamgames

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEcoCompiledEnvironmentAndNativeLimits(t *testing.T) {
	r, ok := Lookup("tyravex.eco.vanilla")
	if !ok {
		t.Fatal("missing Eco")
	}
	if r.AppID != 739590 || r.Binary != "EcoServer" || r.MemoryMB != 8192 || r.LastPort() != 65534 || r.StopSignal != "SIGTERM" || r.StopTimeoutSeconds != 180 || r.ConsoleInput || r.Terminal || r.StopCommand != "" || len(r.Ports) != 2 {
		t.Fatal("invalid native Eco contract")
	}
	if _, err := r.Environment(nil); err == nil {
		t.Fatal("online default accepted without owner token")
	}
	for _, valid := range []map[string]string{{"LAN_ONLY": "true"}, {"SLG_TOKEN": "SyntheticEcoToken_1234"}, {"LAN_ONLY": "false", "SLG_TOKEN": "SyntheticEcoToken_1234", "ADVERTISE_ONLINE": "true"}} {
		if _, err := r.Environment(valid); err != nil {
			t.Fatal(err)
		}
	}
	for key, values := range map[string][]string{"SERVER_NAME": {"", "Name ", "x\x1b"}, "WORLD_NAME": {"../world", "Bad World"}, "MAX_PLAYERS": {"0", "33"}, "SLG_TOKEN": {"bad token", "bad\x7f"}, "LAN_ONLY": {"yes"}, "ADVERTISE_ONLINE": {"true"}} {
		for _, value := range values {
			if _, err := r.Environment(map[string]string{"LAN_ONLY": "true", key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
	if !strings.Contains(r.InstallScript(), "+app_update 739590") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("missing native install verification")
	}
	for _, value := range []string{"eco_arguments", "eco_redacted_line", "SIGTERM", "DOTNET_BUNDLE_EXTRACT_BASE_DIR"} {
		if !strings.Contains(LauncherFor(r), value) {
			t.Fatalf("missing %s", value)
		}
	}
}
func TestEcoLinuxBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux file descriptors and signals")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(python, "-B", "-m", "unittest", "steamgames.configuration.test.eco_test", "-v")
	command.Dir = filepath.Join("..")
	if raw, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Eco native boundary tests failed: %v\n%s", err, raw)
	}
}
