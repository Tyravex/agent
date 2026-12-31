package nativearchive

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestSauerbratenCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.sauerbraten.vanilla")
	if !ok || r.MemoryMB != 512 || r.DiskMB != 3072 || !r.Terminal || !r.Init || r.ConsoleInput || len(r.Ports) != 2 || r.Ports[0].Protocol != "udp" || r.Ports[0].ContainerPort != 28785 || r.Ports[1].HostOffset != 1 || r.Artifact.Bytes != 985823440 || r.LastPort() != 65534 {
		t.Fatal("wrong Sauerbraten contract")
	}
	for _, values := range []map[string]string{{"SERVER_NAME": ""}, {"SERVER_NAME": "x;y"}, {"SERVER_NAME": "x$z"}, {"SERVER_NAME": "x^z"}, {"SERVER_NAME": "x[z]"}, {"SERVER_NAME": "x(z)"}, {"SERVER_NAME": "x\u2028z"}, {"ADMIN_PASSWORD": "short"}, {"ADMIN_PASSWORD": "bad\"password-1234"}, {"MAX_PLAYERS": "17"}, {"PORT": "1"}, {"LAN_ONLY": "yes"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe Sauerbraten values accepted")
		}
	}
	if _, err := r.Environment(map[string]string{"SERVER_NAME": "Sauerbraten Żółw", "ADMIN_PASSWORD": "valid-test-password"}); err != nil {
		t.Fatal(err)
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "def configure_sauerbraten") || strings.Contains(launcher, "def configure_luanti") || len(launcher) > 26000 {
		t.Fatal("launcher module boundary")
	}
}

func TestSauerbratenConfigurationBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux non-following descriptor boundary")
	}
	if output, err := exec.Command("python3", "-B", "-m", "unittest", "configuration.sauerbraten_test").CombinedOutput(); err != nil {
		t.Fatalf("Sauerbraten boundary: %v %s", err, output)
	}
}
