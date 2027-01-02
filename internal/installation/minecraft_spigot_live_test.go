package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Reuse the bounded Minecraft wire probe while verifying Spigot-specific state separately.
func prepareSpigotAcceptance(t *testing.T, ctx context.Context, id string) {
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nlevel-type=minecraft:flat\ngenerate-structures=false\nmax-tick-time=-1\n' >> server.properties`)
}
func verifySpigotAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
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
		t.Fatal("Spigot TCP readiness", err)
	}
	script := `cd /data/project; test -d world || { echo MISSING_WORLD; exit 1; }; test -s spigot.yml || { echo MISSING_GLOBAL_CONFIG; exit 1; }; `
	if restarted {
		script += `test -s world/level.dat || { echo MISSING_SAVED_WORLD; exit 1; }; `
		script += `test "$(cat spigot-owner.txt)" = 'retained-owner-data'; `
	} else {
		script += `printf retained-owner-data > spigot-owner.txt; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo SPIGOT_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := minecraftTestVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "SPIGOT_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	if !restarted {
		// Simulate an existing pre-upgrade container; the stop must restore its policy.
		out, err := exec.CommandContext(ctx, "docker", "container", "update", "--restart", "unless-stopped", containerName(id)).CombinedOutput()
		if err != nil {
			t.Fatalf("legacy restart fixture: %v %s", err, out)
		}
	}
	t.Log("SPIGOT_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

// Confirm a complete world save and a normal process exit after each Spigot cycle.
func verifySpigotNormalExit(t *testing.T, ctx context.Context, id, expectedPolicy string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		ExitCode  int
		OOMKilled bool
	}
	logs, logErr := exec.CommandContext(ctx, "docker", "logs", "--tail", "100", containerName(id)).CombinedOutput()
	// Application stop must exit normally after saving all dimension data.
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 || logErr != nil || !strings.Contains(string(logs), "Saving worlds") || !strings.Contains(string(logs), "ServerLevel[world]") || !strings.Contains(string(logs), "ServerLevel[world_nether]") || !strings.Contains(string(logs), "ServerLevel[world_the_end]") {
		t.Fatalf("Spigot world-save/stop proof: state=%s inspect=%v logs=%v %s", raw, err, logErr, logs)
	}
	minecraftTestVolumeCommand(t, ctx, id, `cd /data/project; for world in world world_nether world_the_end; do test -s "$world/level.dat"; gzip -t "$world/level.dat"; done`)
	policy, policyErr := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.HostConfig.RestartPolicy.Name}}", containerName(id)).Output()
	if policyErr != nil || strings.TrimSpace(string(policy)) != expectedPolicy {
		t.Fatal("original restart policy was not restored", policyErr, string(policy))
	}
	t.Log("MINECRAFT_WORLD_SAVED_NO_OOM_NORMAL_EXIT", state.ExitCode)
}
