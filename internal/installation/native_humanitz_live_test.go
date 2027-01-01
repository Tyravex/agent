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

func verifyHumanitzApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	deadline := time.Now().Add(360 * time.Second)
	const script = `import pathlib,sys
b=pathlib.Path('/app/project');p=b/'HumanitZServer/GameServerSettings.ini';text=p.read_text()
for value in ['ServerName="Tyravex HumanitZ"','Password="IsolatedHumanitZ1234"','AdminPass="IsolatedHumanitZAdmin1234"','SaveName="DedicatedSaveMP"','RCONEnabled=false','PVP=false','Voip=false']:assert value in text
assert p.stat().st_mode&0o777==0o600
assert 't.MaxFPS=30' in (b/'HumanitZServer/Saved/Config/LinuxServer/Engine.ini').read_text()
ports=[int(l.split()[1].split(':')[1],16) for suffix in ['','6'] for l in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]]
assert int(sys.argv[1]) in ports and int(sys.argv[1])+1 in ports and 27015 not in ports
for suffix in ['','6']:
 for line in pathlib.Path('/proc/net/tcp'+suffix).read_text().splitlines()[1:]:
  row=line.split()
  if row[3]=='0A':assert row[1].split(':')[0] in ('0100007F','00000000000000000000000001000000')
secrets=['IsolatedHumanitZ1234','IsolatedHumanitZAdmin1234']
for p in (b/'HumanitZServer/Saved/Logs').glob('*.log'):
 log=p.read_text(errors='replace');assert all(secret not in log for secret in secrets)
native_count=0
for p in pathlib.Path('/proc').glob('[0-9]*/cmdline'):
 try:command=p.read_bytes()
 except OSError:continue
 if b'HumanitZServer-Linux-Shipping' in command and b'python3' not in command:
  native_count+=1
  assert all(secret.encode() not in command for secret in secrets)
assert native_count==1
save=b/'HumanitZServer/Saved/SaveGames/SaveList/Default/DedicatedSaveMP/Save_DedicatedSaveMP.sav'
assert save.stat().st_size>10000 and save.open('rb').read(4)==b'GVAS'
mark=b/'HumanitZServer/Saved/tyravex-owner-note.txt'
if sys.argv[2]=='true':assert mark.read_text()=='preserve humanitz owner configuration' and '; owner retained' in text and 'Rule=keep' in text
else:
 mark.write_text('preserve humanitz owner configuration')
 with (b/'HumanitZServer/GameServerSettings.ini').open('a') as stream:stream.write('\n; owner retained\n[OwnerRules]\nRule=keep\n')
print('HUMANITZ_PRIVATE_GVAS_GAME_QUERY_OWNER_OK')
`
	for time.Now().Before(deadline) {
		result, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(result), "HUMANITZ_PRIVATE_GVAS_GAME_QUERY_OWNER_OK") {
			t.Log("HUMANITZ_PRIVATE_GVAS_GAME_QUERY_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("private settings, GVAS save or assigned UDP isolation not verified")
}
func verifyHumanitzNormalExit(t *testing.T, ctx context.Context, id string) {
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
	if err != nil || !strings.Contains(string(logs), "LogExit: Exiting.") || strings.Contains(string(logs), "Signal 11 caught.") || strings.Contains(string(logs), "IsolatedHumanitZ1234") || strings.Contains(string(logs), "IsolatedHumanitZAdmin1234") {
		t.Fatal("native cleanup or credential isolation not verified")
	}
	t.Log("HUMANITZ_SIGINT130_ENGINE_CLEANUP_NO_OOM_OK")
}
