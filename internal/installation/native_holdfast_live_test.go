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

// Verify the real profile selected by the manager, not a standalone launch prototype.
func verifyHoldfastApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	const script = `import pathlib,socket,sys
b=pathlib.Path('/app/project');p=b/'configs/tyravex-frontlines.txt';text=p.read_text();port=int(sys.argv[1])
d=dict(line.split(' ',1) for line in text.splitlines() if line and not line.startswith(('#','!')))
assert p.stat().st_mode&0o777==0o600 and d['server_password']=='IsolatedHoldfastJoin1234' and d['server_admin_password']=='IsolatedHoldfastAdmin1234'
assert d['server_port']==str(port) and d['steam_query_port']==str(port+1) and d['maximum_players']=='8' and d['frontlines_mode']=='true'
assert 'steam_communications_port' not in d and 'import' not in d
sock=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);sock.settimeout(2)
query=bytes.fromhex('ffffffff54')+b'Source Engine Query\0';sock.sendto(query,('127.0.0.1',port+1));raw=sock.recv(65535)
if raw[4:5]==b'A':sock.sendto(query+raw[5:9],('127.0.0.1',port+1));raw=sock.recv(65535)
assert raw[:5]==bytes.fromhex('ffffffff49');parts=raw[6:].split(bytes([0]),4);tail=parts[4]
assert parts[0]==b'Tyravex Holdfast' and parts[1].lower()==b'countryside' and tail[3]==8 and tail[7]==1
ports={int(line.split()[1].split(':')[1],16) for suffix in ['', '6'] for line in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]}
assert {port,port+1}<=ports
cmd=pathlib.Path('/proc/1/cmdline').read_bytes();assert b'configs/tyravex-frontlines.txt' in cmd
assert b'IsolatedHoldfastJoin1234' not in cmd and b'IsolatedHoldfastAdmin1234' not in cmd
marker=b/'state/owner-note.txt'
if sys.argv[2]=='true':assert marker.read_text()=='preserve holdfast owner data' and d['server_welcome_message']=='RetainedOwnerWelcome'
else:
 marker.write_text('preserve holdfast owner data')
 text=text.replace('server_port '+str(port),'server_port 1').replace('steam_query_port '+str(port+1),'steam_query_port 2')
 text=text.replace('maximum_players 8','maximum_players 150')
 p.write_text(text+'server_welcome_message RetainedOwnerWelcome\n')
print('HOLDFAST_PRIVATE_PROFILE_PORTS_OWNER_OK')
`
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(out), "HOLDFAST_PRIVATE_PROFILE_PORTS_OWNER_OK") {
			t.Log("HOLDFAST_PRIVATE_PROFILE_PORTS_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("native private Frontlines profile, A2S, assigned UDP or owner retention not verified")
}

func verifyHoldfastNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("native Holdfast SIGINT cleanup failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || strings.Contains(string(logs), "IsolatedHoldfastJoin1234") || strings.Contains(string(logs), "IsolatedHoldfastAdmin1234") {
		t.Fatal("native Holdfast credential isolation failed")
	}
	t.Log("HOLDFAST_SIGINT0_NO_OOM_OK")
}
