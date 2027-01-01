package installation

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func verifyNuclearOptionApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(logs, []byte("Steam Game Server logged on successfully.")) || !bytes.Contains(logs, []byte("[DedicatedServerManager] Waiting for Players before loading next map")) {
		t.Fatal("native Steam/readiness not confirmed")
	}
	script := `import json,pathlib,sys
b=pathlib.Path('/app/project');port=int(sys.argv[1]);again=sys.argv[2]=='true'
p=b/'DedicatedServerConfig.json';d=json.loads(p.read_bytes())
assert p.is_file() and not p.is_symlink() and p.stat().st_mode&0o777==0o600
assert d['Hidden'] and d['Port']=={'IsOverride':True,'Value':port} and d['QueryPort']=={'IsOverride':True,'Value':port+1}
raw=sys.stdin.buffer.read(2*1024**2);assert len(raw)<2*1024**2
if d['Password']:assert d['Password'].encode() not in raw
ports={proto:[] for proto in ['udp','tcp']}
for proto in ports:
 for suffix in ['','6']:
  for row in pathlib.Path('/proc/net/'+proto+suffix).read_text().splitlines()[1:]:
   fields=row.split();value=int(fields[1].split(':')[1],16)
   if value in [port,port+1,port+2,7779]:ports[proto].append(value)
assert port+1 in ports['udp'] and not ports['tcp']
note=b/'owner-nuclear-note.txt';ban=b/'ban_list.txt'
if again:assert note.read_text()=='preserve owner data' and d['NoPlayerStopTime']==77.0 and 'owner marker' in ban.read_text()
else:
 note.write_text('preserve owner data');ban.write_text('// owner marker\n');d['NoPlayerStopTime']=77.0;p.write_text(json.dumps(d));p.chmod(0o600)
print('NUCLEAR_NATIVE_PRIVATE_QUERY_SOCKET_OWNER_OK')
`
	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again))
	cmd.Stdin = bytes.NewReader(logs)
	result, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(result), "NUCLEAR_NATIVE_PRIVATE_QUERY_SOCKET_OWNER_OK") {
		t.Fatalf("native private state verification failed: %v %s", err, result)
	}
	t.Log("NUCLEAR_NATIVE_PRIVATE_QUERY_SOCKET_OWNER_OK")
}
func verifyNuclearOptionNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("native Nuclear Option SIGINT stop failed")
	}
	t.Log("NUCLEAR_NATIVE_SIGINT_EXIT0_NO_OOM_OK")
}
