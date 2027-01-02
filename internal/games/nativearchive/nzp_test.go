package nativearchive

import (
	_ "embed"
	"encoding/json"
	nzpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/nzp"
	"github.com/Tyravex/agent/internal/games/nativeruntime"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

//go:embed test/nzp_test.py
var nzpBoundaryTests string

func TestNZPReviewedContract(t *testing.T) {
	r, ok := Lookup("tyravex.nzp.server")
	if !ok || r.ID != "nzp" || !r.Init || !r.ConsoleInput || r.StopSignal != "SIGTERM" || r.StopCommand != "quit" || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.LastPort() != 65535 {
		t.Fatal("wrong NZ:P contract")
	}
	if Capability(r) != "service.native-archive.nzp.v1" {
		t.Fatal("wrong capability")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{{"PORT": "1000"}, {"SERVER_NAME": "a;quit"}, {"SERVER_NAME": "a\nquit"}, {"MAP_NAME": "../outside"}, {"MAP_NAME": "ndu;quit"}, {"MAX_PLAYERS": "5"}, {"SKILL": "4"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe environment accepted", values)
		}
	}
	if !strings.Contains(LauncherFor(r), "/opt/tyravex/nzp/nzportable") || strings.Contains(LauncherFor(r), "configure_assetto") {
		t.Fatal("wrong isolated launcher")
	}
	var identity struct{ EngineCommit, CjsonCommit string }
	raw, err := nzpRuntime.BuildFiles.ReadFile("identity.json")
	if err != nil || json.Unmarshal(raw, &identity) != nil || identity.EngineCommit != "e983e288e692a829f38b39d40b22e030a64840a0" || identity.CjsonCommit != "6d9f2443ab071f86e5d9b43025a40929ec41c46c" {
		t.Fatal("wrong source pin")
	}
}
func TestNZPFilesystemAndAllocationBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("descriptor-safe boundary requires Linux")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	installer := strings.Split(nzpRuntime.Installer, "\nif __name__==")[0]
	source := nativeruntime.BoundedFiles + "\n" + nzpConfiguration + "\n" + installer + "\n" + nzpBoundaryTests
	if out, err := exec.Command(python, "-B", "-c", source).CombinedOutput(); err != nil {
		t.Fatalf("NZ:P boundaries failed: %v %s", err, out)
	}
}
