package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The real manager must retain a valid ZIP world and apply its allocation again.
// This does not claim a public player join or external Steam discovery.
func verifyNecesseApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	for _, command := range []struct{ input, receipt string }{{"players", "Players online: 0/8"}, {"save", "Completed world save"}} {
		started, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.StartedAt}}", containerName(id)).Output()
		if err != nil {
			t.Fatal(err)
		}
		if err := m.consoleInput(ctx, containerName(id), command.input); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(25 * time.Second)
		for {
			logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", strings.TrimSpace(string(started)), "--tail", "200", containerName(id)).CombinedOutput()
			if strings.Contains(string(logs), command.receipt) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("Necesse console receipt missing for " + command.input)
			}
			time.Sleep(time.Second)
		}
	}
	script := `import pathlib,re,stat,sys,zipfile
root=pathlib.Path('/app/project');cfg=root/'cfg/server.cfg';raw=cfg.read_text();port=sys.argv[1]
assert 'port = '+port+',' in raw and 'slots = 8,' in raw and 'pauseWhenEmpty = true,' in raw
assert stat.S_IMODE(cfg.stat().st_mode)==0o600
world=root/'saves/worlds/Tyravex.zip';assert world.stat().st_size>1000
with zipfile.ZipFile(world) as archive:
 assert archive.testzip() is None and len(archive.infolist())>3
 assert all(not pathlib.PurePosixPath(i.filename).is_absolute() and '..' not in pathlib.PurePosixPath(i.filename).parts for i in archive.infolist())
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'motd = owner welcome,' in raw.lower()
else:marker.write_text('persistent owner data')
raw=raw.replace('port = '+port+',','port = 1,')
if sys.argv[2]=='false':raw=re.sub(r'(?im)^\s*motd\s*=.*$', '\tMOTD = owner welcome,', raw) if re.search(r'(?im)^\s*motd\s*=',raw) else raw.replace('SERVER = {','SERVER = {\n\tMOTD = owner welcome,')
cfg.write_text(raw)
print('NECESSE_CONSOLE_ZIP_WORLD_AND_ALLOCATION_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "NECESSE_CONSOLE_ZIP_WORLD_AND_ALLOCATION_OK") {
		t.Fatalf("Necesse acceptance: %v %s", err, output)
	}
	t.Log("NECESSE_CONSOLE_ZIP_WORLD_AND_ALLOCATION_OK")
}
func verifyNecesseNormalExit(t *testing.T, ctx context.Context, m *Manager, id string) {
	t.Helper()
	if err := m.verifyNecesseShutdown(ctx, id); err != nil {
		t.Fatal(err)
	}
	t.Log("NECESSE_SAVED_STOP_EXIT_ZERO_NO_OOM_OK")
}
