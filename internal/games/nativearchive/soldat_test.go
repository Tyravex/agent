package nativearchive

import (
	_ "embed"
	"github.com/Tyravex/agent/internal/games/nativeruntime"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

//go:embed test/soldat_test.py
var soldatBoundaryTests string

func TestSoldatReviewedContract(t *testing.T) {
	r, ok := Lookup("tyravex.soldat.server")
	if !ok || r.ID != "soldat" || !r.Init || !r.Terminal || r.ConsoleInput || r.StopSignal != "SIGTERM" || r.StopCommand != "" || len(r.Ports) != 3 || r.LastPort() != 65525 {
		t.Fatal("wrong Soldat contract")
	}
	if Capability(r) != "service.native-archive.soldat.v1" {
		t.Fatal("wrong capability")
	}
	if _, err := r.Environment(map[string]string{"ADMIN_PASSWORD": "isolated-admin-password"}); err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{{}, {"ADMIN_PASSWORD": "short"}, {"ADMIN_PASSWORD": "isolated-admin-password", "PORT": "1000"}, {"ADMIN_PASSWORD": "isolated-admin-password", "SERVER_NAME": "a;quit"}, {"ADMIN_PASSWORD": "isolated-admin-password", "GAME_MODE": "7"}, {"ADMIN_PASSWORD": "isolated-admin-password", "MAX_PLAYERS": "33"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
	if !strings.Contains(LauncherFor(r), "configure_soldat") || strings.Contains(LauncherFor(r), "configure_assetto") {
		t.Fatal("wrong isolated launcher")
	}
}
func TestSoldatFilesystemAndAllocationBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("descriptor-safe boundary requires Linux")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	source := nativeruntime.BoundedFiles + "\n" + soldatConfiguration + "\n" + soldatBoundaryTests
	if out, err := exec.Command(python, "-B", "-c", source).CombinedOutput(); err != nil {
		t.Fatalf("Soldat boundaries failed: %v %s", err, out)
	}
}
