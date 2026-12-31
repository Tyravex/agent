package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Test both protocol response and persisted owner edits after a fresh start.
func verifySauerbratenApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,socket,stat,sys
port=int(sys.argv[1])
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
 channel.settimeout(3);channel.sendto(b'\x01',('127.0.0.1',port+1));reply=channel.recv(4096)
assert reply[:1]==b'\x01' and len(reply)>12
offset=1
def integer():
 global offset
 value=reply[offset];offset+=1
 if value==128:
  value=int.from_bytes(reply[offset:offset+2],'little',signed=True);offset+=2
 elif value==129:
  value=int.from_bytes(reply[offset:offset+4],'little',signed=True);offset+=4
 elif value>127:value-=256
 return value
assert integer()==0
attributes=integer();assert attributes in (5,7)
values=[integer() for _ in range(attributes)]
assert values[0]>=250 and values[3]==8
assert b'Tyravex Sauerbraten\x00' in reply[offset:]
root=pathlib.Path('/app/project/sauerbraten');owner=root/'server-init.cfg';private=pathlib.Path('/app/.native-sauerbraten/managed.cfg')
raw=private.read_text();assert 'serverport '+str(port)+'\n' in raw and 'updatemaster 0\n' in raw
assert 'publicserver 1\n' in raw and 'maxclients 8\n' in raw
assert stat.S_IMODE(private.stat().st_mode)==0o600
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'servermotd "owner welcome"\n' in owner.read_text()
else:marker.write_text('persistent owner data')
owner.write_text('// owner data\nservermotd "owner welcome"\nserverport 1\n')
private.write_text(raw.replace('serverport '+str(port)+'\n','serverport 1\n'))
print('SAUERBRATEN_PROTOCOL_AND_OWNER_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SAUERBRATEN_PROTOCOL_AND_OWNER_PERSISTENCE_OK") {
		t.Fatalf("Sauerbraten acceptance: %v %s", err, output)
	}
	t.Log("SAUERBRATEN_PROTOCOL_AND_OWNER_PERSISTENCE_OK")
}

// Upstream has no save/quit command: SIGINT yields 130. Retain the real code;
// never describe it as an exit-0 world save or accept forced SIGKILL/OOM.
func verifySauerbratenNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", containerName(id)).Output()
	var containers []struct {
		State struct {
			Running   bool
			ExitCode  int
			OOMKilled bool
		}
	}
	if err != nil || json.Unmarshal(output, &containers) != nil || len(containers) != 1 || containers[0].State.Running || containers[0].State.OOMKilled || containers[0].State.ExitCode != 130 {
		t.Fatalf("Sauerbraten expected SIGINT exit without OOM: %v %s", err, output)
	}
	t.Log("SAUERBRATEN_SIGNAL_EXIT_130_NO_OOM_OK")
}
