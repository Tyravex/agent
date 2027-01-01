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

func verifyRisingWorldApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	const script = `import json,pathlib,sys,urllib.request
b=pathlib.Path('/app/project');p=b/'server.properties';text=p.read_text();port=int(sys.argv[1])
d=dict(line.split('=',1) for line in text.splitlines() if line and not line.startswith(('#','!')))
assert d['Server_Password']=='IsolatedRising1234' and int(d['Server_Port'])==port and d['Settings_MaxPlayers']=='8'
assert p.stat().st_mode&0o777==0o600 and d['Server_Visible']=='False' and d['RCON_Enabled']=='False' and d['Server_RestartEnabled']=='False'
with urllib.request.urlopen('http://127.0.0.1:'+str(port-1)+'/',timeout=2) as reply:
 info=json.loads(reply.read(65536));assert reply.status==200 and info['name']=='Tyravex Rising World' and info['port']==port and info['locked'] and info['pvp'] and not info['legacy'] and info['map']==d['World_Name']
udp=[int(line.split()[1].split(':')[1],16) for suffix in ['','6'] for line in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]]
assert port in udp
count=0
for f in pathlib.Path('/proc').glob('[0-9]*/cmdline'):
 try:command=f.read_bytes()
 except OSError:continue
 if command.split(bytes([0]))[0].endswith(b'RisingWorldServer.x64'):
  count+=1;assert b'IsolatedRising1234' not in command
assert count==1 and (b/'Worlds'/d['World_Name']/'World.db').stat().st_size>100
marker=b/'owner-note.txt'
if sys.argv[2]=='true':assert marker.read_text()=='preserve rising owner data' and d['Server_Description']=='RetainedOwnerDescription'
else:
 marker.write_text('preserve rising owner data')
 text=text.replace('Server_Port='+str(port),'Server_Port=1').replace('Server_Description=','Server_Description=RetainedOwnerDescription',1)
 p.write_text(text)
print('RISING_HTTP_PRIVATE_WORLD_OWNER_OK')
`
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(out), "RISING_HTTP_PRIVATE_WORLD_OWNER_OK") {
			t.Log("RISING_HTTP_PRIVATE_WORLD_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("native HTTP, private properties, retained world or assigned UDP not verified")
}
func verifyRisingWorldNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("native SIGTERM cleanup failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(logs), "STEAM SERVER SHUTDOWN") || strings.Contains(string(logs), "IsolatedRising1234") {
		t.Fatal("native shutdown or credential isolation failed")
	}
	t.Log("RISING_SIGTERM0_NO_OOM_OK")
}
