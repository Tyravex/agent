package installation

import (
	"context"
	"encoding/json"
	ecoRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/eco"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The fixture uses documented offline mode and loopback HTTP; it does not certify owner SLG login or player joins.
func verifyEcoApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	const script = `import http.client,json,pathlib,sys
b=pathlib.Path('/app/project');p=int(sys.argv[1]);config=b/'Configs/Network.eco';network=json.loads(config.read_bytes());storage=json.loads((b/'Configs/Storage.eco').read_bytes())
assert network['Name']=='Tyravex Eco' and network['Password']=='IsolatedEcoJoin1234' and network['DefaultSlots']==4 and not network['PublicServer'] and not network['UPnPEnabled']
assert network['GameServerPort']==p and network['WebServerPort']==p+1 and network['SteamServerPort']==0 and network['RconServerPort']==0 and not network['RconPassword'] and network['ReservedSlots']==0
assert config.stat().st_mode&0o777==0o600 and storage['SaveName']=='Game' and storage['StorageDirectory']=='Storage'
c=http.client.HTTPConnection('127.0.0.1',p+1,timeout=3);c.request('GET','/info');reply=c.getresponse();info=json.loads(reply.read(1048576));c.close();assert reply.status==200 and info['Description']=='Tyravex Eco' and info['HasPassword'] and info['WebPort']==p+1 and info['OnlinePlayers']==0 and info['Version'] and info['WorldSize']
ports={proto:{int(row.split()[1].split(':')[1],16) for suffix in ['','6'] for row in pathlib.Path('/proc/net/'+proto+suffix).read_text().splitlines()[1:] if proto=='udp' or row.split()[3]=='0A'} for proto in ['tcp','udp']};assert p in ports['udp'] and p+1 in ports['tcp']
assert (b/'Storage/Game.eco').stat().st_size>10000 and (b/'Storage/Game.sqlite').stat().st_size>1000
native=[]
for file in pathlib.Path('/proc').glob('[0-9]*/cmdline'):
 try:args=file.read_bytes().split(bytes([0]))
 except (OSError,ProcessLookupError):continue
 if args and args[0].endswith(b'/EcoServer'):native.append(args)
assert len(native)==1 and b'-offline' in native[0] and b'-nogui' in native[0] and all(b'IsolatedEcoJoin1234' not in arg for arg in native[0])
assert pathlib.Path('/sys/fs/cgroup/pids.max').read_text().strip()=='512'
marker=b/'owner-note.txt'
if sys.argv[2]=='true':assert marker.read_text()=='preserve Eco owner data' and network['DetailedDescription']=='Retained Eco description'
else:marker.write_text('preserve Eco owner data')
print('ECO_HTTP_WORLD_PORTS_OWNER_OK')
`
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(out), "ECO_HTTP_WORLD_PORTS_OWNER_OK") {
			t.Log("ECO_HTTP_WORLD_PORTS_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("Eco HTTP, persistent world, private settings or assigned listeners not confirmed")
}
func verifyEcoNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("Eco world-saving SIGTERM failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || strings.Contains(string(logs), "IsolatedEcoJoin1234") {
		t.Fatal("Eco log credential isolation failed")
	}
	const script = `import pathlib,json,sqlite3
b=pathlib.Path('/data/project');p=b/'Storage/Game.sqlite';assert p.stat().st_size>1000
c=sqlite3.connect(p.as_uri()+'?mode=ro',uri=True);assert c.execute('PRAGMA quick_check').fetchall()==[('ok',)];c.close()
network=b/'Configs/Network.eco';value=json.loads(network.read_bytes());value.update(GameServerPort=1,WebServerPort=2,SteamServerPort=3,RconServerPort=4,DetailedDescription='Retained Eco description');network.write_text(json.dumps(value))
storage=b/'Configs/Storage.eco';value=json.loads(storage.read_bytes());value['StorageDirectory']='../outside';storage.write_text(json.dumps(value))
assert (b/'Storage/Game.eco').stat().st_size>10000 and (b/'owner-note.txt').read_text()=='preserve Eco owner data'
print('ECO_SQLITE_SAVE_RESTART_PORT_MUTATION_OK')
`
	args := []string{"run", "--rm", "--pull", "never", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--label", "dev.tyravex.node=egg-expansion-test-node", "--label", "dev.tyravex.service=" + id, "--mount", "type=volume,source=" + volumeName(id) + ",target=/data", "--entrypoint", "python3", ecoRuntime.Image, "-B", "-c", script}
	result, e := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if e != nil || !strings.Contains(string(result), "ECO_SQLITE_SAVE_RESTART_PORT_MUTATION_OK") {
		t.Fatal("Eco stopped world SQLite or retained owner file check failed")
	}
	t.Log("ECO_SIGTERM0_SQLITE_OWNER_OK")
}
