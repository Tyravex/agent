package installation

import (
	"context"
	"encoding/json"
	srb2Runtime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/srb2"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func prepareSRB2TestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var volumes []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &volumes) != nil || len(volumes) != 1 || volumes[0].Labels["dev.tyravex.service"] != id || volumes[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable SRB2 fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original SRB2 owner fixture')
p=base/'.srb2';p.mkdir();(p/'dconfig.cfg').write_text('servername "Owner retained settings"\nmaxplayers 2\n')
print('SRB2_OWNER_FIXTURE_READY')`
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", srb2Runtime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SRB2_OWNER_FIXTURE_READY") {
		t.Fatal("SRB2 fixture preparation failed", err, string(output))
	}
}

func verifySRB2Application(t *testing.T, ctx context.Context, manager *Manager, id string, port int) {
	t.Helper()
	for _, command := range []string{"version", "saveconfig /app/project/.srb2/dconfig.cfg"} {
		if err := manager.consoleInput(ctx, containerName(id), command); err != nil {
			t.Fatal("SRB2 console failed", err)
		}
	}
	time.Sleep(time.Second)
	script := `import json,os,pathlib,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1])
assert (base/'owner-retained.txt').read_text()=='Original SRB2 owner fixture'
udp={int(v.split()[1].split(':')[1],16) for v in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:]}
assert port in udp and 1234 not in udp
assert not os.access('/opt/tyravex/srb2/lsrb2d',os.W_OK)
identity=json.loads(pathlib.Path('/opt/tyravex/srb2/.tyravex-identity.json').read_bytes())
assert identity['sourceCommit']=='8701ef41f617c06e23a7b8ccd2199c160c5d1dd1'
assert pathlib.Path('/opt/tyravex/srb2/source/LICENSE').is_file()
assert not (base/'music.pk3').exists()
s=(base/'.srb2/dconfig.cfg').read_text();assert 'Tyravex SRB2' in s and 'maxplayers "4"' in s
print('SRB2_UDP_SAVED_CONFIGURATION_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "SRB2_UDP_SAVED_CONFIGURATION_OWNER_FILES_OK") {
		t.Fatal("SRB2 application validation failed", err, string(out))
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "200", containerName(id)).CombinedOutput()
	if !strings.Contains(string(logs), "8701ef41") {
		t.Fatal("pinned SRB2 build identity missing")
	}
	t.Log("SRB2_UDP_SAVED_CONFIGURATION_OWNER_FILES_CONSOLE_OK")
}

func verifySRB2NormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("SRB2 normal shutdown failed")
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "100", containerName(id)).CombinedOutput()
	if !strings.Contains(string(logs), "I_ShutdownTcpDriver: shut down") {
		t.Fatal("SRB2 network shutdown unconfirmed")
	}
	t.Log("SRB2_NATIVE_QUIT_EXIT0_NO_OOM_OK")
}
