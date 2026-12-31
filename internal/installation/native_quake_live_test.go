package installation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Native status identifies the running map and proves the real game socket answers.
func verifyQuakeLiveApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,socket,sys
port=int(sys.argv[1]);mode=sys.argv[3] or 'ffa';expected={'ffa':b'Free For All','duel':b'Duel','ca':b'Clan Arena','tdm':b'Team Deathmatch'}[mode]
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
 channel.settimeout(3);endpoint=(socket.gethostbyname(socket.gethostname()),port);query=bytes([255,255,255,255,84])+b'Source Engine Query'+bytes([0]);channel.sendto(query,endpoint);data=channel.recv(65535)
 if data[:5]==bytes([255,255,255,255,65]):channel.sendto(query+data[5:9],endpoint);data=channel.recv(65535)
 assert data[:5]==bytes([255,255,255,255,73]),data[:80]
 fields=data[6:].split(bytes([0]),4)
 assert fields[1]==b'campgrounds' and fields[2]==b'baseq3' and fields[3]==expected and fields[4][3]==16,fields[:4]
base=pathlib.Path('/app/project');marker=base/'tyravex-owner.txt';cfg=base/'baseq3/server.cfg';raw=cfg.read_text()
assert 'set net_port "'+str(port)+'"' in raw and 'set zmq_rcon_enable "0"' in raw
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'Owner arena' in raw
else:
 marker.write_text('persistent owner data');cfg.write_text(raw+'\nset NET_PORT "1"\nset sv_hostname "Owner arena"\nset zmq_rcon_enable "1"\n')
print('QUAKE_LIVE_STATUS_ALLOCATION_AND_OWNER_OK')
`
	deadline := time.Now().Add(45 * time.Second)
	for {
		output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted), os.Getenv("TYRAVEX_QUAKE_LIVE_TEST_FACTORY")).CombinedOutput()
		if err == nil && strings.Contains(string(output), "QUAKE_LIVE_STATUS_ALLOCATION_AND_OWNER_OK") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Quake Live status: %v %s", err, output)
		}
		time.Sleep(time.Second)
	}
	since := time.Now().UTC().Format(time.RFC3339Nano)
	if err := m.consoleInput(ctx, containerName(id), "echo TYRAVEX_QUAKE_LIVE_CONSOLE_OK"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
		for _, line := range strings.Split(string(logs), "\n") {
			if strings.Contains(line, "TYRAVEX_QUAKE_LIVE_CONSOLE_OK") && !strings.Contains(line, "echo ") {
				t.Log("QUAKE_LIVE_STATUS_CONSOLE_AND_OWNER_OK")
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("Quake Live console command not acknowledged")
}
func verifyQuakeLiveNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}}", containerName(id)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(raw)) != "0 false" {
		t.Fatalf("Quake Live quit not clean: %v %s", err, raw)
	}
	t.Log("QUAKE_LIVE_CLEAN_QUIT_ZERO_NO_OOM_OK")
}
