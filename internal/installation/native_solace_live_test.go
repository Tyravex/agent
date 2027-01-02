package installation

import (
	"context"
	"encoding/json"
	solaceRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/solace"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func prepareSolaceTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var objects []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.service"] != id || objects[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable SOLACE fixture")
	}
	script := `from pathlib import Path
import json
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original SOLACE owner fixture')
(base/'servercfg.dat').write_text(json.dumps({'port':1234,'allowAdmin':True,'requireSteamID':False}))
print('SOLACE_OWNER_FIXTURE_READY')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", solaceRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "SOLACE_OWNER_FIXTURE_READY") {
		t.Fatal("SOLACE fixture failed", err, string(out))
	}
}

func verifySolaceApplication(t *testing.T, ctx context.Context, id string, port int) {
	t.Helper()
	script := `import os,pathlib,json,socket,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1])
assert (base/'owner-retained.txt').read_text()=='Original SOLACE owner fixture'
for path in [base/'servercfg.dat',pathlib.Path('/app/.native-solace/home/.config/unity3d/Big Kitty Games/Solace Crafting/servercfg.dat')]:
    config=json.loads(path.read_bytes());assert config['port']==port and config['steamQueryPort']==port
    assert config['isPrivate'] and config['requireSteamID'] and not config['allowAdmin'] and not config['allowModerator']
    assert path.stat().st_mode & 0o777==0o600
binary=pathlib.Path('/opt/tyravex/solace/base/Solace Crafting_Data/Managed/Assembly-CSharp.dll')
assert binary.is_file() and not os.access(binary,os.W_OK)
assert any(p.is_file() and p.name!='.tyravex' for p in (base/'Worlds').rglob('*'))
assert any(p.is_file() and p.name!='.tyravex' for p in pathlib.Path('/app/.native-solace/logs').iterdir())
with socket.create_connection(('127.0.0.1',port),timeout=3):pass
print('SOLACE_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_TCP_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "SOLACE_ALLOCATED_PRIVATE_CONFIG_OWNER_FILES_TCP_OK") {
		t.Fatal("SOLACE validation failed", err, string(out))
	}
	t.Log("SOLACE_ALLOCATED_PRIVATE_CONFIGURATION_OWNER_FILES_TCP_OK")
}

func verifySolaceNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("SOLACE normal shutdown failed")
	}
	t.Log("SOLACE_SHUTDOWN_EXIT0_NO_OOM_OK")
}
