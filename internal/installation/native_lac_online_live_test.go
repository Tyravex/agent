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

func verifyLACOnlineApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	script := `import hashlib,json,pathlib,re,socket,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1]);again=sys.argv[2]=='true'
p=base/'.config/unity3d/MA/LAC/ServerConfig.txt';assert p.is_file() and not p.is_symlink() and p.stat().st_mode&0o777==0o600
text=p.read_text();data={line.split('=',1)[0].strip().lower():line.split('=',1)[1].strip() for line in text.splitlines() if '=' in line}
assert data['starting port']==str(port) and data['share to community']=='false' and data['lock down']=='true' and data['restart timer']=='never' and data['anti-cheat']=='enabled'
assert re.fullmatch('[0-9]{12,16}',data['admin code']) and re.fullmatch('[A-Za-z0-9._~+/-]{16,64}',data['password'])
raw=sys.stdin.buffer.read(2*1024**2);assert len(raw)<2*1024**2
assert all(data[key].encode() not in raw for key in ['admin code','password'])
if data['server password']!='none':assert data['server password'].encode() not in raw
assert b'[NetworkManager] Server scene changed: TrainFacility' in raw
digest=hashlib.sha256((data['admin code']+'\n'+data['password']).encode()).hexdigest()
note=base/'owner-lac-note.txt';proof=base/'.lac-private-state-digest'
if again:assert note.read_text()=='preserve owner data' and proof.read_text()==digest and 'custom setting=keep' in text
else:
 note.write_text('preserve owner data');proof.write_text(digest);proof.chmod(0o600);p.write_text(text+'\n(Owner)\ncustom setting=keep\n');p.chmod(0o600)
prefs=p.with_name('prefs');assert prefs.is_file() and not prefs.is_symlink() and prefs.stat().st_mode&0o777==0o600 and prefs.stat().st_size>0
def udp_open(target):
 with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
  channel.settimeout(.3);channel.connect(('127.0.0.1',target));channel.send(bytes([0]))
  try:channel.recv(2048);return True
  except ConnectionRefusedError:return False
  except TimeoutError:return True
assert udp_open(port) and not udp_open(port+9)
print('LAC_NATIVE_PRIVATE_STATE_IPV4_OWNER_OK')
`
	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again))
	cmd.Stdin = bytes.NewReader(logs)
	result, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(result), "LAC_NATIVE_PRIVATE_STATE_IPV4_OWNER_OK") {
		t.Fatalf("LAC private state/network verification failed: %v %s", err, result)
	}
	t.Log("LAC_NATIVE_PRIVATE_STATE_IPV4_OWNER_OK")
}
func verifyLACOnlineNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("LAC native normal stop failed")
	}
	t.Log("LAC_NATIVE_SIGINT_EXIT0_NO_OOM_OK")
}
