package nativearchive

import (
	clusterioRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/clusterio"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestClusterioCompiledRuntime(t *testing.T) {
	r, ok := Lookup("tyravex.clusterio.standalone")
	if !ok || r.ID != "clusterio" || r.ConsoleInput || !r.Init || r.LastPort() != 65534 || r.StopSignal != "SIGTERM" || r.StopTimeoutSeconds != 180 || len(r.Ports) != 2 || r.Ports[0].Protocol != "udp" || r.Ports[1].Protocol != "tcp" || r.Ports[1].HostOffset != 1 || r.SupportArtifact == nil {
		t.Fatal("wrong standalone contract")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{{"SERVER_NAME": "a;quit"}, {"SERVER_NAME": ""}, {"LAN_ONLY": "false"}, {"NODE_OPTIONS": "--inspect"}, {"PORT": "1234"}, {"MAX_PLAYERS": "129"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unreviewed environment")
		}
	}
	text := LauncherFor(r)
	if !strings.Contains(text, "CLUSTERIO_STANDALONE_READY") || strings.Contains(text, "def configure_nwn") {
		t.Fatal("wrong selected runtime")
	}
	if !strings.Contains(clusterioRuntime.Installer, "NATIVE_ARCHIVE_EXISTING_PROJECT") {
		t.Fatal("nonempty project must remain protected")
	}
	for _, name := range []string{"source.py", "package.json", "package-lock.json", "factorio_wrapper.py", "identity.json"} {
		if _, err := clusterioRuntime.BuildFiles.ReadFile(name); err != nil {
			t.Fatal(err)
		}
	}
}

// Descriptor, symlink, FIFO and private-port checks require the native Linux filesystem.
func TestClusterioBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux filesystem boundaries")
	}
	cmd := exec.Command("python3", "-B", "-m", "unittest", "nativearchive.test.clusterio_test", "-v")
	cmd.Dir = filepath.Join("..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Clusterio boundaries: %v %s", err, out)
	}
}
