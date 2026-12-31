package steamgames

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestNecesseCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.necesse.vanilla")
	if !ok || r.AppID != 1169370 || r.Binary != "jre/bin/java" || r.Configuration != "necesse" || r.MemoryMB != 1024 || r.DiskMB != 2048 || r.StopCommand != "stop" || !r.ConsoleInput || !r.Terminal || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.Ports[0].ContainerPort != 14159 {
		t.Fatal("wrong Necesse contract")
	}
	for _, values := range []map[string]string{{"WORLD_NAME": "../world"}, {"WORLD_NAME": ""}, {"WORLD_NAME": "world.zip"}, {"WORLD_NAME": "world name"}, {"WORLD_NAME": strings.Repeat("a", 33)}, {"MAX_PLAYERS": "33"}, {"PAUSE_WHEN_EMPTY": "yes"}, {"PORT": "1"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe Necesse values accepted")
		}
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "def configure_necesse") || strings.Contains(launcher, "def configure_rust") || len(launcher) > 26000 {
		t.Fatal("launcher module boundary")
	}
}

func TestNecesseConfigurationBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux non-following descriptor boundary")
	}
	if output, err := exec.Command("python3", "-B", "-m", "unittest", "configuration.necesse_test").CombinedOutput(); err != nil {
		t.Fatalf("Necesse boundary: %v %s", err, output)
	}
}
