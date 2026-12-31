package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func verifyOpenRAApplication(t *testing.T, ctx context.Context, id string, port int, mod string, restarted bool) {
	t.Helper()
	if mod == "" {
		mod = "ra"
	}
	script := `import json,pathlib,socket,struct,sys
port=int(sys.argv[1]);mod=sys.argv[2];again=sys.argv[3]=='true';data=b''
with socket.create_connection(('127.0.0.1',port),timeout=5) as channel:
 channel.settimeout(5)
 while len(data)<32768:
  part=channel.recv(4096)
  if not part:break
  data+=part
  if b'HandshakeRequest' in data and b'playtest-20261026' in data:break
assert struct.unpack('<i',data[:4])[0]==7 and ('Mod: '+mod).encode() in data and b'playtest-20261026' in data
p=pathlib.Path('/app/.native-openra')/mod/'settings.yaml'
assert not p.is_symlink() and p.stat().st_mode&0o777==0o600 and p.read_text()=='Server:\n\tPassword: isolated-openra-1234\n'
note=pathlib.Path('/app/project/owner-openra-note.txt')
if again:assert note.read_text()=='preserve owner data'
else:note.write_text('preserve owner data')
assert json.loads(pathlib.Path('/app/project/.tyravex-openra-source.json').read_text())['version']=='playtest-20261026'
print('OPENRA_HANDSHAKE_PRIVATE_CONFIG_OWNER_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), mod, strconv.FormatBool(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "OPENRA_HANDSHAKE_PRIVATE_CONFIG_OWNER_OK") {
		t.Fatalf("OpenRA handshake/private configuration failed: %v %s", err, output)
	}
	args, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .Config.Cmd}}", containerName(id)).Output()
	if err != nil || strings.Contains(string(args), "isolated-openra-1234") {
		t.Fatal("joining password entered Docker arguments")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || strings.Contains(string(logs), "isolated-openra-1234") {
		t.Fatal("joining password entered application logs")
	}
	t.Log("OPENRA_HANDSHAKE_PRIVATE_CONFIG_OWNER_OK " + mod)
}
func verifyOpenRANormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode  int
		OOMKilled bool
		Running   bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 130 {
		t.Fatalf("OpenRA normal SIGINT stop failed: %v %s", err, raw)
	}
	t.Log("OPENRA_SIGINT_130_NO_OOM_OK")
}
