package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	rageRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/ragecoop"
)

func prepareRageCoopTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var objects []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.service"] != id || objects[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable RAGE fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original RAGE owner fixture')
(base/'Settings.xml').write_bytes(b'<Settings><Port>1234</Port><AutoUpdate>true</AutoUpdate><UseZeroTier>true</UseZeroTier><MaxLatency>321</MaxLatency></Settings>')
print('RAGE_OWNER_FIXTURE_READY')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", rageRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "RAGE_OWNER_FIXTURE_READY") {
		t.Fatal("RAGE fixture failed", err, string(out))
	}
}

func verifyRageCoopApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int) {
	t.Helper()
	before, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err := manager.consoleInput(ctx, containerName(id), "RAGE_MANAGER_CONSOLE_ACK"); err != nil {
		t.Fatal("RAGE console failed", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
		if strings.Count(string(logs), "RAGE_MANAGER_CONSOLE_ACK") > strings.Count(string(before), "RAGE_MANAGER_CONSOLE_ACK") {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("RAGE application did not acknowledge application input")
	}
	script := `import os,pathlib,sys,xml.etree.ElementTree as ET
base=pathlib.Path('/app/project');port=int(sys.argv[1]);private=pathlib.Path('/app/.native-ragecoop')
assert (base/'owner-retained.txt').read_text()=='Original RAGE owner fixture'
config=ET.fromstring((private/'server.xml').read_bytes())
assert config.findtext('Port')==str(port) and config.findtext('MaxLatency')=='321'
for key in ['AutoUpdate','AnnounceSelf','UseZeroTier','UseP2P','UseVoice']:assert config.findtext(key)=='false'
assert (base/'Settings.xml').stat().st_mode & 0o777 == 0o600
assert (private/'server.xml').stat().st_mode & 0o777 == 0o600
assert not os.access('/opt/tyravex/ragecoop/RageCoop.Server.dll',os.W_OK)
assert any(row.split()[1].endswith(':'+format(port,'04X')) for row in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:] if len(row.split())>1)
assert pathlib.Path('/opt/tyravex/ragecoop-source/source/LICENSE').is_file()
print('RAGE_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "RAGE_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_OK") {
		t.Fatal("RAGE validation failed", err, string(out))
	}
	t.Log("RAGECOOP_ALLOCATED_PRIVATE_CONFIGURATION_OWNER_FILES_CONSOLE_OK")
}

func verifyRageCoopNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("RAGE normal shutdown failed")
	}
	t.Log("RAGECOOP_SHUTDOWN_EXIT0_NO_OOM_OK")
}
