package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	tachRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/tachyon"
)

func prepareTachyonTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var objects []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.service"] != id || objects[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable TACHYON fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original TACHYON owner fixture')
(base/'config.cfg').write_bytes(b'SERVER_PORT=1234\nALLOW_SERVER_RESET=1\nSTAR_DENSITY=55\n')
print('TACHYON_OWNER_FIXTURE_READY')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", tachRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TACHYON_OWNER_FIXTURE_READY") {
		t.Fatal("TACHYON fixture failed", err, string(out))
	}
}

func verifyTachyonApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int) {
	t.Helper()
	before, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err := manager.consoleInput(ctx, containerName(id), "/help"); err != nil {
		t.Fatal("TACHYON console failed", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
		if strings.Count(string(logs), "[Server] Server commands:") > strings.Count(string(before), "[Server] Server commands:") {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("TACHYON application did not acknowledge application input")
	}
	script := `import os,pathlib,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1]);private=pathlib.Path('/app/.native-tachyon/state')
assert (base/'owner-retained.txt').read_text()=='Original TACHYON owner fixture'
for path in [base/'config.cfg',private/'config.cfg']:
    content=path.read_bytes()
    assert ('SERVER_PORT='+str(port)+'\n').encode() in content
    assert b'ALLOW_SERVER_RESET=0\n' in content and b'STAR_DENSITY=55\n' in content
    assert path.stat().st_mode & 0o777==0o600
assert not os.access('/opt/tyravex/tachyon/server.jar',os.W_OK)
for protocol in ['tcp','udp']:
    assert any(row.split()[1].endswith(':'+format(port,'04X')) for row in pathlib.Path('/proc/net/'+protocol).read_text().splitlines()[1:] if len(row.split())>1)
assert pathlib.Path('/opt/tyravex/tachyon/.tyravex-identity.json').is_file()
print('TACHYON_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TACHYON_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_OK") {
		t.Fatal("TACHYON validation failed", err, string(out))
	}
	t.Log("TACHYON_ALLOCATED_PRIVATE_CONFIGURATION_OWNER_FILES_CONSOLE_OK")
}

func verifyTachyonNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("TACHYON normal shutdown failed")
	}
	t.Log("TACHYON_SHUTDOWN_EXIT0_NO_OOM_OK")
}
