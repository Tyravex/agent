package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Test the application's receipt and saved world, not just an echoed input line.
func verifyProjectZomboidApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	// The vendor wrapper prints argv; the direct bundled-Java path must not expose the delivered secret.
	logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	command, _ := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .Config.Cmd}}", containerName(id)).CombinedOutput()
	if strings.Contains(string(logs), "isolated-dummy-password") || strings.Contains(string(command), "isolated-dummy-password") {
		t.Fatal("administrator credential leaked into logs or Docker command")
	}
	for _, command := range []struct{ input, receipt string }{{"players", "Players connected (0):"}, {"save", "Saving finish"}} {
		since := time.Now().UTC().Format(time.RFC3339Nano)
		if err := m.consoleInput(ctx, containerName(id), command.input); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
			if strings.Contains(string(logs), command.receipt) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("Project Zomboid receipt missing: " + command.input)
			}
			time.Sleep(time.Second)
		}
	}
	script := `import pathlib,sqlite3,stat,sys
b=pathlib.Path('/app/project');p=b/'data/Server/Tyravex.ini';raw=p.read_text();port=sys.argv[1]
assert 'DefaultPort='+port+'\n' in raw and 'UDPPort='+str(int(port)+1)+'\n' in raw
assert 'MaxPlayers=8\n' in raw and 'RCONPort=0\n' in raw and 'RCONPassword=\n' in raw and 'UPnP=false\n' in raw
world=b/'data/Saves/Multiplayer/Tyravex';assert (world/'map_t.bin').stat().st_size>0 and (world/'WorldDictionary.bin').stat().st_size>0
databases=list((b/'data/db').glob('*.db'));assert databases
for database in databases:
 with sqlite3.connect('file:'+str(database)+'?mode=ro',uri=True) as db:assert db.execute('PRAGMA quick_check').fetchone()==('ok',)
marker=b/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'PublicName=Owner game\n' in raw
else:marker.write_text('persistent owner data')
raw=raw.replace('DefaultPort='+port+'\n','DefaultPort=1\n').replace('UDPPort='+str(int(port)+1)+'\n','UDPPort=2\n')
if sys.argv[2]=='false':raw=raw.replace('PublicName=Tyravex\n','PublicName=Owner game\n')
p.write_text(raw);print('PZ_NATIVE_CONSOLE_WORLD_SQLITE_ALLOCATION_AND_OWNER_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "PZ_NATIVE_CONSOLE_WORLD_SQLITE_ALLOCATION_AND_OWNER_OK") {
		t.Fatalf("Project Zomboid acceptance: %v %s", err, output)
	}
	t.Log("PZ_NATIVE_CONSOLE_WORLD_SQLITE_ALLOCATION_AND_OWNER_OK")
}
func verifyProjectZomboidNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.StartedAt}}", containerName(id)).Output()
	parts := strings.Fields(string(raw))
	if err != nil || len(parts) != 3 || parts[0] != "0" || parts[1] != "false" {
		t.Fatalf("Project Zomboid quit not clean: %v %s", err, raw)
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", parts[2], "--tail", "150", containerName(id)).CombinedOutput()
	text := string(logs)
	quit := strings.LastIndex(text, `command entered via server console (System.in): "quit"`)
	if quit < 0 || !strings.Contains(text[quit:], "Saving finish") || strings.Contains(text[quit:], "Exception") {
		t.Fatal("normal quit did not confirm world save")
	}
	t.Log("PZ_SAVED_QUIT_EXIT_ZERO_NO_OOM_OK")
}
