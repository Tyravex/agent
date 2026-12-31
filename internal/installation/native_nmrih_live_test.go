package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Parse a real Source A2S response; Docker liveness is insufficient evidence.
func verifyNMRIHApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,socket,sys
port=int(sys.argv[1]);query=bytes([255,255,255,255,84])+b'Source Engine Query'+bytes([0])
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
 channel.settimeout(3);endpoint=(socket.gethostbyname(socket.gethostname()),port);channel.sendto(query,endpoint);data=channel.recv(65535)
 if data[:5]==bytes([255,255,255,255,65]):channel.sendto(query+data[5:9],endpoint);data=channel.recv(65535)
 assert data[:5]==bytes([255,255,255,255,73]);fields=data[6:].split(bytes([0]),4)
 assert fields[1]==b'nmo_broadway' and fields[2]==b'nmrih' and fields[3]==b'NMRiH: Classic'
 assert fields[4][3]==8
base=pathlib.Path('/app/project');marker=base/'tyravex-owner.txt';cfg=base/'nmrih/cfg/tyravex-owner-test.cfg'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and cfg.read_text()=='// owner configuration\n'
else:marker.write_text('persistent owner data');cfg.write_text('// owner configuration\n')
print('NMRIH_A2S_IDENTITY_MAP_SLOTS_AND_OWNER_OK')
`
	queryDeadline := time.Now().Add(45 * time.Second)
	var lastOutput []byte
	for {
		output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
		if err == nil && strings.Contains(string(output), "NMRIH_A2S_IDENTITY_MAP_SLOTS_AND_OWNER_OK") {
			break
		}
		lastOutput = output
		if time.Now().After(queryDeadline) {
			t.Fatalf("NMRiH A2S readiness did not settle: %s", lastOutput)
		}
		time.Sleep(time.Second)
	}
	since := time.Now().UTC().Format(time.RFC3339Nano)
	if err := m.consoleInput(ctx, containerName(id), "echo TYRAVEX_NMRIH_CONSOLE_OK"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
		for _, line := range strings.Split(string(logs), "\n") {
			if strings.Contains(line, "TYRAVEX_NMRIH_CONSOLE_OK") && !strings.Contains(line, "echo ") {
				t.Log("NMRIH_A2S_CONSOLE_AND_OWNER_OK")
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("NMRiH console command was not acknowledged")
}
func verifyNMRIHNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}}", containerName(id)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(raw)) != "0 false" {
		t.Fatalf("NMRiH graceful quit not clean: %v %s", err, raw)
	}
	t.Log("NMRIH_CLEAN_QUIT_ZERO_NO_OOM_OK")
}
