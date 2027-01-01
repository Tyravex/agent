package nativearchive

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNWNCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.neverwinter.nights.enhanced")
	if !ok {
		t.Fatal("missing NWN")
	}
	if !r.Terminal || !r.ConsoleInput || !r.Init || r.StopCommand != "quit" || r.StopSignal != "SIGTERM" || r.StopTimeoutSeconds != 90 || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.Ports[0].ContainerPort != 5121 || r.Artifact.Bytes != 64780418 || r.Artifact.SHA256 != "e46444749cbd1f8238802b8c6d603ba8ed9252e6f1f835f2b5bd4933db6b96f3" {
		t.Fatal("wrong native contract")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for _, v := range []map[string]string{{"MODULE_NAME": "../world"}, {"SERVER_NAME": "a;quit"}, {"JOIN_PASSWORD": "short"}, {"MAX_PLAYERS": "65"}, {"PORT": "1234"}, {"AUTOSAVE_MINUTES": "0"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe native configuration accepted")
		}
	}
	if !strings.Contains(LauncherFor(r), "forcesave 2 tyravex") || strings.Contains(LauncherFor(r), "def supervise_application") {
		t.Fatal("missing selected bounded supervisor")
	}
}
func TestNWNBoundedFilesAndAcknowledgedStop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux descriptor and PTY boundaries")
	}
	cmd := exec.Command("python3", "-B", "-m", "unittest", "nativearchive.test.nwn_test", "-v")
	cmd.Dir = filepath.Join("..")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("NWN boundary: %v %s", err, output)
	}
}
