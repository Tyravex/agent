package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	teeRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/teeworlds"
)

func prepareTeeworldsTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var objects []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.service"] != id || objects[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable TEE fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original TEE owner fixture')
(base/'server.cfg').write_text('sv_port 1234\nsv_motd "Retained MOTD"\necho OWNER_SCRIPT_MUST_NOT_EXECUTE\n')
print('TEE_OWNER_FIXTURE_READY')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", teeRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TEE_OWNER_FIXTURE_READY") {
		t.Fatal("TEE fixture failed", err, string(out))
	}
}

func verifyTeeworldsApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int) {
	t.Helper()
	before, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err := manager.consoleInput(ctx, containerName(id), "echo TEE_MANAGER_CONSOLE_ACK"); err != nil {
		t.Fatal("TEE console failed", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
		if strings.Count(string(logs), "TEE_MANAGER_CONSOLE_ACK") > strings.Count(string(before), "TEE_MANAGER_CONSOLE_ACK") {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("TEE application did not acknowledge application input")
	}
	script := `import json,os,pathlib,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1]);private=pathlib.Path('/app/.native-teeworlds')
assert (base/'owner-retained.txt').read_text()=='Original TEE owner fixture'
config=(private/'state/managed.cfg').read_bytes()
assert b'sv_port "'+str(port).encode()+b'"' in config and b'sv_motd "Retained MOTD"' in config
assert b'OWNER_SCRIPT_MUST_NOT_EXECUTE' not in config
assert (base/'server.cfg').stat().st_mode & 0o777 == 0o600
assert (private/'console-key').stat().st_mode & 0o777 == 0o600
assert not os.access('/opt/tyravex/teeworlds/teeworlds_srv',os.W_OK)
assert any(row.split()[1].endswith(':'+format(port,'04X')) for row in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:] if len(row.split())>1)
assert pathlib.Path('/opt/tyravex/teeworlds/source/license.txt').is_file()
print('TEE_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TEE_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_OK") {
		t.Fatal("TEE validation failed", err, string(out))
	}
	t.Log("TEEWORLDS_ALLOCATED_PRIVATE_CONFIGURATION_OWNER_FILES_CONSOLE_OK")
}

func verifyTeeworldsNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("TEE normal shutdown failed")
	}
	t.Log("TEEWORLDS_SHUTDOWN_EXIT0_NO_OOM_OK")
}
