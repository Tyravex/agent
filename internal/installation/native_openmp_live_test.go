package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Exercise the real protocol and owner-file round trip, not just Docker port metadata.
func verifyOpenMPApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int, restarted bool) {
	t.Helper()
	script := `import json,pathlib,socket,stat,struct,sys
port=int(sys.argv[1]);header=b'SAMP'+socket.inet_aton('127.0.0.1')+struct.pack('<H',port)+b'i'
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as sock:
 sock.settimeout(2);sock.sendto(header,('127.0.0.1',port));reply=sock.recv(2048)
 assert reply[:11]==header and struct.unpack_from('<H',reply,14)[0]==20 and b'Tyravex open.mp' in reply
root=pathlib.Path('/app/project/Server');target=root/'config.json';config=json.loads(target.read_bytes());marker=root/'scriptfiles/tyravex-acceptance.txt'
assert config['network']['port']==port and config['network']['bind']=='0.0.0.0'
assert not config['rcon']['enable'] and not config['artwork']['enable'] and not config['announce']
assert stat.S_IMODE(target.stat().st_mode)==0o600
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and config['language']=='Owner language' and config['game']['weather']==7
else:marker.write_text('persistent owner data')
config['network']['port']=1;config['language']='Owner language';config['game']['weather']=7
target.write_text(json.dumps(config))
print('OPENMP_QUERY_CONFIGURATION_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "OPENMP_QUERY_CONFIGURATION_PERSISTENCE_OK") {
		t.Fatalf("open.mp query/configuration: %v %s", err, output)
	}
	since := time.Now().UTC().Format(time.RFC3339Nano)
	if err := manager.consoleInput(ctx, containerName(id), "cmdlist"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		output, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
		if strings.Contains(string(output), "Console commands:") {
			t.Log("OPENMP_QUERY_CONSOLE_AND_PERSISTENCE_OK")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("open.mp console did not acknowledge cmdlist")
}

func verifyOpenMPNormalExit(t *testing.T, ctx context.Context, id string) {
	verifyNanoLimboNormalExit(t, ctx, id)
	t.Log("OPENMP_CLEAN_NORMAL_EXIT_OK")
}
