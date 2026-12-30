package workspacefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativeArchivePreflightChecksActualExecutable(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	req := Request{StartupMode: "native-game", Entrypoint: "bin/server", PackageManager: "none"}
	if len(preflight(root, req)["startBlockers"].([]string)) != 1 {
		t.Fatal("missing executable accepted")
	}
	if err := os.Mkdir(filepath.Join(directory, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(directory, "bin/server")
	if err := os.WriteFile(file, []byte("server binary"), 0755); err != nil {
		t.Fatal(err)
	}
	if len(preflight(root, req)["startBlockers"].([]string)) != 0 {
		t.Fatal("valid executable rejected")
	}
	for _, mode := range []string{"native-game", "steam-game"} {
		req.StartupMode = mode
		for _, entrypoint := range []string{"bin/server", "/bin/server"} {
			req.Entrypoint = entrypoint
			if len(preflight(root, req)["startBlockers"].([]string)) != 0 {
				t.Fatal("project-relative executable rejected", mode, entrypoint)
			}
		}
		for _, entrypoint := range []string{"", "../server", "bin/../server", "bin/server\\outside"} {
			req.Entrypoint = entrypoint
			if len(preflight(root, req)["startBlockers"].([]string)) != 1 {
				t.Fatal("unsafe executable path accepted", mode, entrypoint)
			}
		}
	}
	req.Entrypoint = "bin/server"
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0755); err != nil {
		t.Fatal(err)
	}
	if len(preflight(root, req)["startBlockers"].([]string)) != 1 {
		t.Fatal("directory accepted as executable")
	}
}
