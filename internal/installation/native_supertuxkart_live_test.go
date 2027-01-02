package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	stkRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/supertuxkart"
)

func prepareSuperTuxKartTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var objects []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.service"] != id || objects[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable STK fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original STK owner fixture')
(base/'server_config.xml').write_text('<server-config version="6"><server-port value="1234"/><motd value="retained"/></server-config>')
print('STK_OWNER_FIXTURE_READY')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", stkRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "STK_OWNER_FIXTURE_READY") {
		t.Fatal("STK fixture failed", err, string(out))
	}
}

func verifySuperTuxKartApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int) {
	t.Helper()
	before, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err := manager.consoleInput(ctx, containerName(id), "help"); err != nil {
		t.Fatal("STK console failed", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
		if strings.Count(string(logs), "Available command:") > strings.Count(string(before), "Available command:") {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("STK application did not acknowledge help")
	}
	script := `import json,os,pathlib,sys,xml.etree.ElementTree as ET
sys.path.insert(0,'/opt/tyravex/supertuxkart/control')
from server_query import query
base=pathlib.Path('/app/project');port=int(sys.argv[1]);status=query(port+1)
assert status['port']==port and status['maximum']==8 and status['current']==0 and status['password'] and status['mode']==3
assert (base/'owner-retained.txt').read_text()=='Original STK owner fixture'
config=ET.fromstring((base/'server_config.xml').read_bytes())
assert config.find('server-port').attrib['value']==str(port)
assert config.find('motd').attrib['value']=='retained'
assert config.find('validating-player').attrib['value']=='true'
assert (base/'server_config.xml').stat().st_mode & 0o777 == 0o600
assert not os.access('/opt/tyravex/supertuxkart/supertuxkart',os.W_OK)
identity=json.loads(pathlib.Path('/opt/tyravex/supertuxkart/.tyravex-identity.json').read_bytes())
assert identity['sourceCommit']=='1fb491f507216c5d181ccd85f29ff08eca003827' and identity['noAudioPayload']
assert pathlib.Path('/opt/tyravex/supertuxkart/source/COPYING').is_file()
assert not list(pathlib.Path('/opt/tyravex/supertuxkart/data').rglob('*.ogg'))
print('STK_ALLOCATED_QUERY_PRIVATE_CONFIG_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "STK_ALLOCATED_QUERY_PRIVATE_CONFIG_OWNER_FILES_OK") {
		t.Fatal("STK validation failed", err, string(out))
	}
	t.Log("SUPERTUXKART_ALLOCATED_QUERY_PRIVATE_CONFIGURATION_OWNER_FILES_CONSOLE_OK")
}

func verifySuperTuxKartNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("STK normal shutdown failed")
	}
	t.Log("SUPERTUXKART_QUIT_EXIT0_NO_OOM_OK")
}
