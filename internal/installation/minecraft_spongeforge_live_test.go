package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Reuse the bounded Minecraft wire probe while verifying SpongeForge-specific state separately.
func prepareSpongeForgeAcceptance(t *testing.T, ctx context.Context, id string) {
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nlevel-type=minecraft:flat\ngenerate-structures=false\nmax-tick-time=-1\n' >> server.properties`)
}
func verifySpongeForgeAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Minute)
	var err error
	for time.Now().Before(deadline) {
		err = minecraftTestStatus(port)
		if err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		t.Fatal("SpongeForge TCP readiness", err)
	}

	started, startedErr := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.StartedAt}}", containerName(id)).Output()
	if startedErr != nil {
		t.Fatal(startedErr)
	}
	logs, logErr := exec.CommandContext(ctx, "docker", "logs", "--since", strings.TrimSpace(string(started)), containerName(id)).CombinedOutput()
	if logErr != nil || !strings.Contains(string(logs), "Registered service [PaginationService]") {
		t.Fatal("SpongeForge did not initialize in this cycle", logErr)
	}
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; test -s mods/.tyravex-spongeforge.jar; test -s forge-26.4.1-68.0.0-shim.jar`)
	script := `cd /data/project; test -d world || { echo MISSING_WORLD; exit 1; }; test -s config/sponge/global.conf || { echo MISSING_GLOBAL_CONFIG; exit 1; }; `
	if restarted {
		script += `test -s world/level.dat || { echo MISSING_SAVED_WORLD; exit 1; }; `
		script += `test "$(cat spongeforge-owner.txt)" = 'retained-owner-data'; `
	} else {
		script += `printf retained-owner-data > spongeforge-owner.txt; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo SPONGEFORGE_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := minecraftTestVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "SPONGEFORGE_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	t.Log("SPONGEFORGE_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

// SpongeForge 26.4.1 saves all dimensions under the shared world directory, unlike older Folia.
func verifySpongeForgeNormalExit(t *testing.T, ctx context.Context, id string) {
	verifyMinecraftSavedExit(t, ctx, id, "All dimensions are saved")
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; test -s world/level.dat; gzip -t world/level.dat`)
}
