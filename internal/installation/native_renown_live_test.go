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

func verifyRenownApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	const script = `import pathlib,json,sys
b=pathlib.Path('/app/project');c=b/'Renown_Combat/Saved/Config/LinuxServer';p=c/'Game.ini';text=p.read_text()
for value in ['ServerName=Tyravex Renown','ServerPassword=IsolatedRenown1234','AdminPassword=IsolatedRenownAdmin1234','GameSaveName=Tyravex','EnableRCON=False']:assert value in text
vendor=b/'.tyravex-renown/vendor-auth.json';auth=json.loads(vendor.read_text())
assert set(auth)=={'DedicatedServerClientId','DedicatedServerClientSecret'}
for p in [p,c/'Engine.ini',c/'OnlineSubsystemRedpointEOS.ini',vendor]:assert p.stat().st_mode&0o777==0o600
assert 'NetServerMaxTickRate=30' in (c/'OnlineSubsystemRedpointEOS.ini').read_text()
ports=[int(l.split()[1].split(':')[1],16) for suffix in ['','6'] for l in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]]
assert int(sys.argv[1]) in ports and int(sys.argv[1])+1 in ports
assert 27015 not in ports
for suffix in ['','6']:
 for line in pathlib.Path('/proc/net/tcp'+suffix).read_text().splitlines()[1:]:
  row=line.split()
  if row[3]=='0A':assert row[1].split(':')[0] in ('0100007F','00000000000000000000000001000000')
secrets=[*auth.values(),'IsolatedRenown1234','IsolatedRenownAdmin1234']
native_logs=[]
for p in (b/'Renown_Combat/Saved/Logs').glob('*.log'):
 log=p.read_text(errors='replace');assert all(secret not in log for secret in secrets)
 native_logs.append(log)
assert any('(max tick rate 30)' in log for log in native_logs)
for p in pathlib.Path('/proc').glob('[0-9]*/cmdline'):
 try:command=p.read_bytes()
 except OSError:continue
 if b'Renown_CombatServer-Linux-Shipping' in command and b'python3' not in command:
  assert all(secret.encode() not in command for secret in secrets)
save=b/'Renown_Combat/Saved/SaveGames/Tyravex.sav'
assert save.stat().st_size>10000 and save.read_bytes()[:4]==b'GVAS'
mark=b/'Renown_Combat/Saved/tyravex-owner-note.txt'
if sys.argv[2]=='true':
 assert mark.read_text()=='preserve renown owner configuration'
 pass
else:
 mark.write_text('preserve renown owner configuration')
 pass
print('RENOWN_PRIVATE_GVAS_GAME_BEACON_OWNER_OK')
`
	for time.Now().Before(deadline) {
		result, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(result), "RENOWN_PRIVATE_GVAS_GAME_BEACON_OWNER_OK") {
			t.Log("RENOWN_PRIVATE_GVAS_GAME_BEACON_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("private vendor/owner settings, GVAS save or assigned UDP isolation not verified")
}
func verifyRenownNormalExit(t *testing.T, ctx context.Context, id string) {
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
	if err != nil || !strings.Contains(string(logs), "LogExit: Exiting.") || strings.Contains(string(logs), "Signal 11 caught.") || strings.Contains(string(logs), "IsolatedRenown1234") || strings.Contains(string(logs), "IsolatedRenownAdmin1234") {
		t.Fatal("native cleanup or credential isolation not verified")
	}
	const owner = `import pathlib
p=pathlib.Path('/app/project/Renown_Combat/Saved/Config/LinuxServer/Game.ini')
text=p.read_text()
flag=p.parent/'tyravex-stopped-config-marker'
if flag.exists():
 assert '; owner retained' in text and 'Rule=keep' in text
else:
 with p.open('a') as stream:stream.write('\n; owner retained\n[OwnerRules]\nRule=keep\n')
 flag.write_text('first stopped owner edit')
`
	// The stopped container cannot exec. A short isolated helper edits only this test volume.
	volume := "tyravex-data-" + id
	result, e := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--pids-limit", "32", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--mount", "type=volume,source="+volume+",target=/app", "--entrypoint", "python3", "tyravex-steam-game-runtime:a42d62fd3bf4-v6", "-B", "-c", owner).CombinedOutput()
	if e != nil || len(result) != 0 {
		t.Fatal("stopped owner configuration setup failed")
	}
	t.Log("RENOWN_SIGINT130_ENGINE_CLEANUP_NO_OOM_OK")
}
