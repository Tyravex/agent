package nativearchive

import (
	"strings"
	"testing"
)

func TestOpenMPCompiledRecipe(t *testing.T) {
	r, ok := Lookup("tyravex.openmp.vanilla")
	if !ok || r.MemoryMB != 256 || r.Artifact.Bytes != 32109734 || r.StopCommand != "exit" || !r.ConsoleInput || !r.Init || !r.Terminal || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.Ports[0].ContainerPort != 7777 || r.LastPort() != 65535 {
		t.Fatal("incorrect open.mp contract")
	}
	for _, v := range []map[string]string{{"PORT": "1"}, {"MAX_PLAYERS": "0"}, {"MAX_PLAYERS": "101"}, {"LAN_ONLY": "yes"}, {"SERVER_NAME": "bad\nport 1"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "def configure_openmp") || strings.Contains(launcher, "def configure_mindustry") || !strings.Contains(launcher, "def supervise_application") {
		t.Fatal("launcher module isolation failed")
	}
}
