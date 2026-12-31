package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Standalone server acceptance never supplies, downloads or tests music/charts.
// A matching game-client join remains a deployment check.
func verifyCloneHeroApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import configparser,pathlib,stat,sys
root=pathlib.Path('/app/project/build/linux-x64');path=root/'settings.ini';config=configparser.RawConfigParser();config.read(path);port=int(sys.argv[1])
assert config.getint('online','maxplayers')==4 and config.getint('online','maxspectators')==4
assert config.get('redis','redis_enable')=='0' and config.get('udpevents','udp_events_enable')=='0'
assert stat.S_IMODE(path.stat().st_mode)==0o600
listeners=[row.split()[1] for row in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:] if row.split()[1].endswith(':'+format(port,'04X'))]
assert listeners==['00000000:'+format(port,'04X')],listeners
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and config.get('online','lowsongspeed')=='75'
else:marker.write_text('persistent owner data')
config.set('online','lowsongspeed','75');config.set('online','maxplayers','99');config.set('redis','redis_enable','1');config.set('udpevents','udp_events_enable','1')
with path.open('w') as stream:config.write(stream)
print('CLONE_HERO_ALLOCATION_AND_OWNER_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "CLONE_HERO_ALLOCATION_AND_OWNER_PERSISTENCE_OK") {
		t.Fatal(err, string(output))
	}
	t.Log("CLONE_HERO_ALLOCATION_AND_OWNER_PERSISTENCE_OK")
}

// The pinned standalone server ends its ephemeral lobby on SIGINT (130).
// Do not claim a save/quit command or accept an OOM/SIGKILL as normal Stop.
func verifyCloneHeroNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(output)) != "130 false false" {
		t.Fatal("Clone Hero SIGINT did not finish normally", err, string(output))
	}
	t.Log("CLONE_HERO_SIGNAL_EXIT_130_NO_OOM_OK")
}
