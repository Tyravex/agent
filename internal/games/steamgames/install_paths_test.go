package steamgames

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompiledSteamInstallerFileArguments(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("exercise the actual POSIX installer commands on Linux")
	}
	for _, name := range []string{"Holdfast NaW", "native' server", "native $(touch unexpected)"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, name)
			if err := os.WriteFile(path, []byte("native fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
			script := (Recipe{ID: "compiled-path-fixture", Binary: name}).InstallScript()
			var commands []string
			for _, line := range strings.Split(script, "\n") {
				if strings.HasPrefix(line, "test -s ") || strings.HasPrefix(line, "chmod u+x ") {
					commands = append(commands, strings.ReplaceAll(line, "/app/project/", root+"/"))
				}
			}
			if len(commands) != 2 {
				t.Fatal("missing installer file checks")
			}
			command := exec.Command("sh", "-c", "set -eu\n"+strings.Join(commands, "\n"))
			command.Dir = root
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("compiled executable path lost its argument boundary: %v: %s", err, output)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode()&0o100 == 0 {
				t.Fatal("installer did not update the intended executable")
			}
			if _, err := os.Stat(filepath.Join(root, "unexpected")); !os.IsNotExist(err) {
				t.Fatal("compiled path was evaluated as shell syntax")
			}
		})
	}
}
