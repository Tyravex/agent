package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Test real console receipts and persistence; never claim an authenticated client join.
func verifyPowerNukkitXApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,stat,sys,yaml,hashlib,socket
root=pathlib.Path('/app/project');path=root/'pnx.yml';data=yaml.safe_load(path.read_bytes());port=int(sys.argv[1])
assert data['settings']['port']==port and data['settings']['xboxAuth'] and not data['misc-settings']['enableMetrics']
net=data['network-settings']['nethernet'];assert net['signalingPort']==port and net['udpPort']==port and net['signalingMode']=='builtin' and net['stun-servers']==[]
assert not data['network-settings']['enableQuery']
with socket.create_connection(('127.0.0.1',port),timeout=3) as client:client.sendall(b'GET / HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n');response=client.recv(1024);assert response.startswith(b'HTTP/'),response[:80]
assert stat.S_IMODE(path.stat().st_mode)==0o600
key=root/'keys/identity.pem';assert key.is_file() and stat.S_IMODE(key.stat().st_mode)==0o600
digest=hashlib.sha256(key.read_bytes()).hexdigest();marker=root/'tyravex-identity-digest.txt'
assert (root/'worlds/world/level.dat').stat().st_size>100
if sys.argv[2]=='true':assert marker.read_text()==digest and data['gameplay-settings']['difficulty']==3
else:marker.write_text(digest)
data['gameplay-settings']['difficulty']=3;data['settings']['port']=1;net['udpPort']=0;net['stun-servers']=['stun:invalid.example:3478']
path.write_text(yaml.safe_dump(data,sort_keys=False));print('PNX_NATIVE_HTTP_WORLD_PRIVATE_CONFIGURATION_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "PNX_NATIVE_HTTP_WORLD_PRIVATE_CONFIGURATION_OK") {
		t.Fatal(err, string(output))
	}
	t.Log("PNX_NATIVE_HTTP_WORLD_PRIVATE_CONFIGURATION_OK")
	for _, command := range []string{"list", "save-all"} {
		if err := m.consoleInput(ctx, containerName(id), command); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		out, _ := exec.CommandContext(ctx, "docker", "logs", "--since", "30s", containerName(id)).CombinedOutput()
		if strings.Contains(string(out), "Saved the world") {
			t.Log("PNX_REAL_SAVE_ALL_RECEIPT_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("native save receipt missing")
}
func verifyPowerNukkitXNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(out)) != "0 false false" {
		t.Fatal(err, string(out))
	}
	out, err = exec.CommandContext(ctx, "docker", "logs", "--since", "30s", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Stopping the server") || !strings.Contains(string(out), "Unloading level") {
		t.Fatal("normal stop/unload receipt missing", err)
	}
	t.Log("PNX_WORLD_UNLOAD_EXIT_ZERO_NO_OOM_OK")
}
