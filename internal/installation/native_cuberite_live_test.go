package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"os/exec"
	"strings"
	"testing"
)

// First boot may keep chunks in memory; acceptance requires real region files after normal stop.
func verifyCuberiteSavedWorld(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	script := `from pathlib import Path
p=Path('/data/project/world');assert (p/'level.dat').is_file() and (p/'level.dat').stat().st_size>0
assert any(f.is_file() and not f.is_symlink() and f.stat().st_size>0 for f in (p/'region').glob('*.mca'))
print('CUBERITE_SAVED_WORLD_OK')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--read-only", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--mount", "type=volume,source="+volumeName(id)+",target=/data,readonly", "--entrypoint", "python3", nativearchive.RuntimeImage, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "CUBERITE_SAVED_WORLD_OK") {
		t.Fatalf("Cuberite save acceptance failed: %v %s", err, out)
	}
	t.Log("CUBERITE_SAVED_WORLD_OK")
}

// Cuberite and Limbo share the protocol acceptance probe, not engine-specific game tools.
func verifyCuberiteStatus(t *testing.T, ctx context.Context, id string, port int) {
	verifyNativeMinecraftStatus(t, ctx, id, port, 20, "")
}
