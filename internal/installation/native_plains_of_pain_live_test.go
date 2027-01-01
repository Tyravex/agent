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

func verifyPlainsOfPainApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	deadline := time.Now().Add(180 * time.Second)
	const script = `import json,pathlib,sys,socket
b=pathlib.Path('/app/project');p=b/'configs/tyravex.json';d=json.loads(p.read_bytes());port=int(sys.argv[1])
assert d['serverName']=='Tyravex Plains of Pain' and d['password']=='IsolatedPlains1234' and d['port']==port and d['queryPort']==port+1 and d['mapId']==1024 and d['ttr']==0
assert p.stat().st_mode&0o777==0o600 and d['maxPlayers']==8
udp=[int(line.split()[1].split(':')[1],16) for suffix in ['','6'] for line in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]]
assert port in udp and port+1 in udp
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.settimeout(3);s.sendto(b'\xff\xff\xff\xffTSource Engine Query\x00',('127.0.0.1',port+1));answer=s.recv(4096)
if answer[4:5]==b'A':
 s.sendto(b'\xff\xff\xff\xffTSource Engine Query\x00'+answer[5:9],('127.0.0.1',port+1));answer=s.recv(4096)
assert answer[4:5]==b'I' and d['serverName'].encode() in answer
for suffix in ['','6']:
 for line in pathlib.Path('/proc/net/tcp'+suffix).read_text().splitlines()[1:]:
  row=line.split()
  if row[3]=='0A':assert row[1].split(':')[0] in ('0100007F','00000000000000000000000001000000')
native_count=0
for p in pathlib.Path('/proc').glob('[0-9]*/cmdline'):
 try:command=p.read_bytes()
 except OSError:continue
 if b'PlainsOfPain.x86_64' in command.split(bytes([0]))[0] and b'python3' not in command:
  native_count+=1;assert b'IsolatedPlains1234' not in command
assert native_count==1
data=b/d['userdir']/d['namespace'];world=data/'worlds/worlds.dat';assert world.stat().st_size>100 and world.open('rb').read(8)==bytes.fromhex('0001000000ffffff')
assert (data/'profiles/0/characters.dat').stat().st_size>100
marker=data/'owner-note.txt'
if sys.argv[2]=='true':assert marker.read_text()=='preserve plains owner data' and d['ownerSettings']=={'note':'preserve'}
else:
 marker.write_text('preserve plains owner data');d['ownerSettings']={'note':'preserve'};d['port']=1;d['queryPort']=2;p=(b/'configs/tyravex.json');p.write_text(json.dumps(d))
print('PLAINS_PRIVATE_WORLD_A2S_GAME_QUERY_OWNER_OK')
`
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(out), "PLAINS_PRIVATE_WORLD_A2S_GAME_QUERY_OWNER_OK") {
			t.Log("PLAINS_PRIVATE_WORLD_A2S_GAME_QUERY_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("private JSON, retained world or allocated UDP/A2S not verified")
}
func verifyPlainsOfPainNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("native SIGINT cleanup failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || strings.Contains(string(logs), "DirectoryNotFoundException") || strings.Contains(string(logs), "IsolatedPlains1234") {
		t.Fatal("native data directory or credential isolation failed")
	}
	t.Log("PLAINS_SIGINT0_NO_OOM_OK")
}
