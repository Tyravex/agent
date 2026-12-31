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
func verifyLeft4DeadApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	mode := "coop"
	script := `import pathlib,socket,sys
port=int(sys.argv[1]);query=bytes([255,255,255,255,84])+b'Source Engine Query'+bytes([0])
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
 channel.settimeout(3);endpoint=(socket.gethostbyname(socket.gethostname()),port);channel.sendto(query,endpoint);data=channel.recv(65535)
 if data[:5]==bytes([255,255,255,255,65]):channel.sendto(query+data[5:9],endpoint);data=channel.recv(65535)
 assert data[:5]==bytes([255,255,255,255,73]);fields=data[6:].split(bytes([0]),4)
 assert fields[1]==b'l4d_hospital01_apartment' and fields[2]==b'left4dead' and fields[3]==b'L4D - Co-op - Normal', fields[:4]
 assert fields[4][3]==(8 if sys.argv[3]=='versus' else 4)
 # This legacy engine reports mode in the game description above, not EDF keywords.
 rest=fields[4][9:];version,rest=rest.split(bytes([0]),1);flags=rest[0];rest=rest[1:]
 if flags&128:rest=rest[2:]
 if flags&16:rest=rest[8:]
 if flags&64:rest=rest[2:];_,rest=rest.split(bytes([0]),1)
 tags=b''
 if flags&32:tags,rest=rest.split(bytes([0]),1)
 print('L4D1_SERVER_TAGS',tags.decode('utf-8','replace'))
 assert fields[3]==b'L4D - Co-op - Normal' and fields[4][3]==4

base=pathlib.Path('/app/project');marker=base/'tyravex-owner.txt';cfg=base/'left4dead/cfg/tyravex-owner-test.cfg'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and cfg.read_text()=='// owner configuration\n'
else:marker.write_text('persistent owner data');cfg.write_text('// owner configuration\n')
print('L4D1_A2S_IDENTITY_MAP_SLOTS_AND_OWNER_OK')
`
	queryDeadline := time.Now().Add(45 * time.Second)
	for {
		output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted), mode).CombinedOutput()
		if err == nil && strings.Contains(string(output), "L4D1_A2S_IDENTITY_MAP_SLOTS_AND_OWNER_OK") {
			break
		}
		if time.Now().After(queryDeadline) {
			t.Fatalf("Left 4 Dead A2S readiness: %v %s", err, output)
		}
		time.Sleep(time.Second)
	}
	since := time.Now().UTC().Format(time.RFC3339Nano)
	if err := m.consoleInput(ctx, containerName(id), "echo TYRAVEX_L4D1_CONSOLE_OK"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
		for _, line := range strings.Split(string(logs), "\n") {
			if strings.Contains(line, "TYRAVEX_L4D1_CONSOLE_OK") && !strings.Contains(line, "echo ") {
				t.Log("L4D1_A2S_CONSOLE_AND_OWNER_OK")
				t.Log("L4D1_ACTUAL_MODE_" + mode)
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("Left 4 Dead console command was not acknowledged")
}
func verifyLeft4DeadNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}}", containerName(id)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(raw)) != "0 false" {
		t.Fatalf("Left 4 Dead graceful quit not clean: %v %s", err, raw)
	}
	t.Log("L4D1_CLEAN_QUIT_ZERO_NO_OOM_OK")
}
