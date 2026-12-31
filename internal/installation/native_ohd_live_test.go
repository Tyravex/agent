package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Steam owns the gameplay transport. A2S and engine allocation are independently verified; client joins remain deployment checks.
func verifyOHDApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,socket,sys
root=pathlib.Path('/app/project');port=int(sys.argv[1]);rows=[row.split() for row in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:]]
assert any(row[1]=='00000000:'+format(port+1,'04X') for row in rows),'missing A2S query listener'
for row in pathlib.Path('/proc/net/tcp').read_text().splitlines()[1:]:
 parts=row.split()
 if parts[3]=='0A':assert parts[1].startswith('0100007F:'),'unexpected public TCP management listener'
q=bytes([255,255,255,255,84])+b'Source Engine Query'+bytes([0]);s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.settimeout(4);endpoint=('127.0.0.1',port+1);s.sendto(q,endpoint);d=s.recv(65535)
if d[4]==65:s.sendto(q+d[5:9],endpoint);d=s.recv(65535)
assert d[:5]==bytes([255,255,255,255,73]);offset=6;result={}
for key in ['name','map','folder','game']:
 end=d.index(0,offset);result[key]=d[offset:end].decode();offset=end+1
assert result==dict(name='Tyravex OHD',map='Test Map (AAS)',folder='Harsh Doorstop',game='Harsh Doorstop'),result
assert d[offset+3]==8,('wrong A2S slot limit',d[offset+3])
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data'
else:marker.write_text('persistent owner data')
print('OHD_A2S_QUERY_ENGINE_ALLOCATION_OWNER_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "OHD_A2S_QUERY_ENGINE_ALLOCATION_OWNER_OK") {
		t.Fatal(err, string(output))
	}
	t.Log("OHD_A2S_QUERY_ENGINE_ALLOCATION_OWNER_OK")
	output, err = exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), fmt.Sprintf("listening on port %d", port)) || !strings.Contains(string(output), "SteamNetDriver") {
		t.Fatal("native Steam transport allocation receipt absent")
	}

}
func verifyOHDNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(output)) != "143 false false" {
		t.Fatal("OHD SIGTERM did not finish normally", err, string(output))
	}
	output, err = exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Game engine shut down") || !strings.Contains(string(output), "LogExit: Exiting.") || strings.Contains(string(output), "Fatal error!") {
		t.Fatal("native shutdown receipt absent or crash occurred")
	}
	t.Log("OHD_SIGTERM_143_NO_OOM_ENGINE_SHUTDOWN_OK")
}
