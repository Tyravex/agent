package installation

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func prepareArclightAcceptance(t *testing.T, ctx context.Context, id string) {
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; test ! -d world; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nlevel-type=minecraft:flat\ngenerate-structures=false\nmax-tick-time=-1\nmax-players=4\n' >> server.properties`)
}

// Test both reviewed loaders through the real manager; a native process alone is not sufficient.
func verifyArclightAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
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
		t.Fatal("Arclight TCP readiness", err)
	}
	script := `cd /data/project; test -d world; `
	if restarted {
		script += `test -s world/level.dat; test "$(cat arclight-owner.txt)" = 'retained-owner-data'; test "$(sha256sum world/uid.dat | cut -d ' ' -f 1)" = "$(cat arclight-world-uid.sha256)"; `
	} else {
		script += `printf retained-owner-data > arclight-owner.txt; sha256sum world/uid.dat | cut -d ' ' -f 1 > arclight-world-uid.sha256; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo ARCLIGHT_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := minecraftTestVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "ARCLIGHT_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	t.Log("ARCLIGHT_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

func verifyArclightNormalExit(t *testing.T, ctx context.Context, id string) {
	// Arclight logs each dimension save rather than Vanilla's final all-dimensions sentence.
	verifyMinecraftSavedExit(t, ctx, id, "Saving chunks for level")
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; test -s world/level.dat; test -s world/uid.dat; test -d world/DIM-1/data; test -d world/DIM1/data`)
}
