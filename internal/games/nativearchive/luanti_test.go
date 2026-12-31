package nativearchive

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestLuantiCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.luanti.minetest")
	if !ok || r.MemoryMB != 256 || r.DiskMB != 512 || !r.Init || r.ConsoleInput || r.Terminal || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.Ports[0].ContainerPort != 30000 || r.Artifact.Bytes != 2697648 || r.SupportArtifact == nil || r.SupportArtifact.Bytes != 3333022 {
		t.Fatal("wrong Luanti contract")
	}
	for _, values := range []map[string]string{{"SERVER_NAME": "\"\"\""}, {"SERVER_NAME": " { "}, {"SERVER_NAME": "unsafe\u2028name"}, {"PORT": "1"}, {"MAX_PLAYERS": "0"}, {"MAX_PLAYERS": "65"}, {"LAN_ONLY": "yes"}, {"SERVER_NAME": "bad\nport = 1"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("invalid Luanti environment accepted")
		}
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "def configure_luanti") || strings.Contains(launcher, "def configure_openmp") || len(launcher) > 26000 {
		t.Fatal("launcher module boundary")
	}
}
func TestLuantiLinuxConfigurationAndPackageBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux descriptor and file-type boundary")
	}
	output, err := exec.Command("python3", "-B", "-m", "unittest", "configuration.luanti_test").CombinedOutput()
	if err != nil {
		t.Fatalf("Luanti boundary: %v %s", err, output)
	}
}
