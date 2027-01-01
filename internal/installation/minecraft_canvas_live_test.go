package installation

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Reuse the bounded Minecraft wire probe while verifying Canvas-specific state separately.
func prepareCanvasAcceptance(t *testing.T, ctx context.Context, id string) {
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nlevel-type=minecraft:flat\ngenerate-structures=false\nmax-tick-time=-1\n' >> server.properties`)
}
func verifyCanvasAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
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
		t.Fatal("Canvas TCP readiness", err)
	}
	script := `cd /data/project; test -d world || { echo MISSING_WORLD; exit 1; }; test -s config/paper-global.yml || { echo MISSING_GLOBAL_CONFIG; exit 1; }; `
	if restarted {
		script += `test -s world/level.dat || { echo MISSING_SAVED_WORLD; exit 1; }; `
		script += `test "$(cat canvas-owner.txt)" = 'retained-owner-data'; `
	} else {
		script += `printf retained-owner-data > canvas-owner.txt; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo CANVAS_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := minecraftTestVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "CANVAS_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	t.Log("CANVAS_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

// Canvas 26.3 saves all dimensions under the shared world directory, unlike older Folia.
func verifyCanvasNormalExit(t *testing.T, ctx context.Context, id string) {
	verifyMinecraftSavedExit(t, ctx, id, "Saved all worlds")
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; test -s world/level.dat; for dimension in overworld the_nether the_end; do test -d "world/dimensions/minecraft/$dimension/region" || { echo MISSING_SAVED_DIMENSION; exit 1; }; done`)
}
