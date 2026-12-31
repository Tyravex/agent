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

func verifyJC3MPApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, again bool) {
	t.Helper()
	script := `import json,pathlib,sys,urllib.request,urllib.error
b=pathlib.Path('/app/project');port=int(sys.argv[1]);again=sys.argv[2]=='true'
p=b/'config.json';assert not p.is_symlink() and p.stat().st_mode&0o777==0o600
d=json.loads(p.read_bytes());assert d['password']=='isolated-jc3mp-1234' and d['port']==port and d['queryPort']==port+1 and d['httpPort']==port+3 and d['announce'] is False
for proto,target in [('udp',port),('udp',port+1),('tcp',port+3)]:
 rows=''.join(pathlib.Path('/proc/net/'+proto+suffix).read_text() for suffix in ['','6']).splitlines()
 assert any(len(row.split())>3 and row.split()[0]!='sl' and int(row.split()[1].split(':')[1],16)==target for row in rows)
note=b/'owner-jc3mp-note.txt'
if again:assert note.read_text()=='preserve owner data' and d['description']=='Owner description'
else:
 note.write_text('preserve owner data');d['description']='Owner description';p.write_text(json.dumps(d))
try:
 with urllib.request.urlopen('http://127.0.0.1:'+str(port+3)+'/',timeout=4) as response:assert response.status==200
except urllib.error.HTTPError as error:assert error.code==404
print('JC3MP_NATIVE_PORTS_PRIVATE_CONFIG_OWNER_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "JC3MP_NATIVE_PORTS_PRIVATE_CONFIG_OWNER_OK") {
		t.Fatalf("native JC3MP ports/config check failed: %v %s", err, output)
	}
	args, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .Config.Cmd}}", containerName(id)).Output()
	if err != nil || strings.Contains(string(args), "isolated-jc3mp-1234") {
		t.Fatal("joining secret leaked to arguments")
	}
	if err = m.consoleInput(ctx, containerName(id), "perf"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		raw, e := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
		if e != nil || strings.Contains(string(raw), "isolated-jc3mp-1234") {
			t.Fatal("joining secret leaked to native logs")
		}
		if strings.Contains(string(raw), "tickrate=") {
			t.Log("JC3MP_NATIVE_PORTS_PRIVATE_CONFIG_OWNER_OK")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("native JC3MP console response missing")
}
func verifyJC3MPNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode  int
		OOMKilled bool
		Running   bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("JC3MP normal native exit failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).Output()
	if err != nil || strings.Contains(string(logs), "Fatal Python") {
		t.Fatal("JC3MP controller shutdown failed")
	}
	t.Log("JC3MP_NATIVE_QUIT_EXIT0_NO_OOM_OK")
}
