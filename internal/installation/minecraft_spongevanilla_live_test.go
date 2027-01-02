package installation

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Reuse the bounded Minecraft wire probe while verifying SpongeVanilla-specific state separately.
func prepareSpongeVanillaAcceptance(t *testing.T, ctx context.Context, id string) {
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nlevel-type=minecraft:flat\ngenerate-structures=false\nmax-tick-time=-1\n' >> server.properties`)
}
func verifySpongeVanillaAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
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
		t.Fatal("SpongeVanilla TCP readiness", err)
	}
	script := `cd /data/project; test -d world || { echo MISSING_WORLD; exit 1; }; test -s config/sponge/global.conf || { echo MISSING_GLOBAL_CONFIG; exit 1; }; `
	if restarted {
		script += `test -s world/level.dat || { echo MISSING_SAVED_WORLD; exit 1; }; `
		script += `test "$(cat spongevanilla-owner.txt)" = 'retained-owner-data'; `
	} else {
		script += `printf retained-owner-data > spongevanilla-owner.txt; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo SPONGE_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := minecraftTestVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "SPONGE_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	t.Log("SPONGE_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

// SpongeVanilla 26.3 saves all dimensions under the shared world directory, unlike older Folia.
func verifySpongeVanillaNormalExit(t *testing.T, ctx context.Context, id string) {
	verifyMinecraftSavedExit(t, ctx, id, "All dimensions are saved")
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; test -s world/level.dat; gzip -t world/level.dat`)
}
