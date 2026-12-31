package installation

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Keep the real acceptance small; these are fixture settings, not product defaults.
func prepareQuiltAcceptance(t *testing.T, ctx context.Context, id string) {
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nmax-tick-time=-1\n' >> server.properties`)
}

func verifyQuiltAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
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
		t.Fatal("Quilt TCP readiness", err)
	}
	script := `cd /data/project; test -s world/level.dat; test -s libraries/tyravex/quilt/minecraft-server.jar; grep -Fx 'serverJar=libraries/tyravex/quilt/minecraft-server.jar' quilt-server-launcher.properties; `
	if restarted {
		script += `test "$(cat quilt-owner.txt)" = 'retained-owner-data'; `
	} else {
		script += `printf retained-owner-data > quilt-owner.txt; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo QUILT_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := minecraftTestVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "QUILT_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	t.Log("QUILT_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

func verifyQuiltNormalExit(t *testing.T, ctx context.Context, id string) {
	verifyMinecraftSavedExit(t, ctx, id, "All dimensions are saved")
}
