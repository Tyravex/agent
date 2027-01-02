package supertuxkart

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompiledSuperTuxKartRuntimeContext(t *testing.T) {
	directory := t.TempDir()
	if err := WriteBuildContext(directory); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"source.py", "identity.json", "launch.py", "configuration.py", "supervisor.py", "server_query.py", "bounded_file.py", "stdin_supervisor.py"} {
		info, err := os.Stat(filepath.Join(directory, name))
		if err != nil || !info.Mode().IsRegular() {
			t.Fatal("missing fixed runtime module", name)
		}
	}
	raw, err := os.ReadFile(filepath.Join(directory, "identity.json"))
	if err != nil || len(raw) > 1024*1024 {
		t.Fatal("invalid bounded identity")
	}
	var identity struct {
		SourceCommit   string
		NoAudioPayload bool
	}
	if json.Unmarshal(raw, &identity) != nil || identity.SourceCommit != "1fb491f507216c5d181ccd85f29ff08eca003827" || !identity.NoAudioPayload {
		t.Fatal("source identity drift")
	}
}

func TestSuperTuxKartConfigurationQueryAndSupervisor(t *testing.T) {
	python := "python3"
	if runtime.GOOS == "windows" {
		python = "python"
	}
	executable, err := exec.LookPath(python)
	if err != nil {
		t.Fatal("Python is required for STK boundaries", err)
	}
	directory := t.TempDir()
	if err = WriteBuildContext(directory); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-B", "-m", "unittest", "discover", "-s", "test", "-p", "*_test.py", "-v")
	command.Env = append(os.Environ(), "PYTHONPATH="+directory, "PYTHONDONTWRITEBYTECODE=1")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("STK boundaries failed: %v %s", err, out)
	}
}
