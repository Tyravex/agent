package steamgames

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestQuakeLiveCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.quakelive.vanilla")
	if !ok || r.AppID != 349090 || r.Binary != "qzeroded.x64" || r.Configuration != "quake-live" || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" {
		t.Fatal("wrong native Quake Live contract")
	}
	for _, v := range []map[string]string{{"STARTUP_MAP": "../map"}, {"FACTORY": "ffa;quit"}, {"MAX_PLAYERS": "33"}, {"SERVER_TYPE": "0"}, {"PORT": "1"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("accepted unreviewed configuration", v)
		}
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "def configure_quake_live") || strings.Contains(launcher, "def configure_rust") || len(launcher) > 26000 {
		t.Fatal("launcher module boundary")
	}
}
func TestQuakeLiveConfigurationBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux non-following descriptor boundary")
	}
	if output, err := exec.Command("python3", "-B", "-m", "unittest", "configuration.quake_live_test").CombinedOutput(); err != nil {
		t.Fatalf("Quake Live boundary: %v %s", err, output)
	}
}
