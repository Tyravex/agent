package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func verifyMordhauApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	const script = `import pathlib,json,sys
b=pathlib.Path('/app/project');c=b/'Mordhau/Saved/Config/LinuxServer';p=c/'Game.ini';text=p.read_text()
for value in ['ServerName=Tyravex Mordhau','ServerPassword=IsolatedMordhau1234','AdminPassword=IsolatedMordhauAdmin1234']:assert value in text
for p in [p,c/'Engine.ini']:assert p.stat().st_mode&0o777==0o600
ports=[int(l.split()[1].split(':')[1],16) for suffix in ['','6'] for l in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]]
assert int(sys.argv[1]) in ports and int(sys.argv[1])+1 in ports
mark=b/'Mordhau/Saved/tyravex-owner-note.txt'
if sys.argv[2]=='true':assert mark.read_text()=='preserve mordhau owner configuration'
else:mark.write_text('preserve mordhau owner configuration')
print('MORDHAU_PRIVATE_GAME_BEACON_OWNER_OK')
`
	for time.Now().Before(deadline) {
		result, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(result), "MORDHAU_PRIVATE_GAME_BEACON_OWNER_OK") {
			t.Log("MORDHAU_PRIVATE_GAME_BEACON_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("private owner settings or allocated native game/beacon UDP not verified")
}
func verifyMordhauNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 130 {
		t.Fatal("native SIGINT cleanup failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(logs), "LogExit: Exiting.") || strings.Contains(string(logs), "Signal 11 caught.") || strings.Contains(string(logs), "IsolatedMordhau1234") || strings.Contains(string(logs), "IsolatedMordhauAdmin1234") {
		t.Fatal("native cleanup or credential isolation not verified")
	}
	t.Log("MORDHAU_SIGINT130_ENGINE_CLEANUP_NO_OOM_OK")
}
