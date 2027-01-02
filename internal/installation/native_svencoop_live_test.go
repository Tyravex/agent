package installation

import (
	"context"
	"encoding/json"
	"fmt"
	svencoopRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/svencoop"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func prepareSvenCoopTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var volumes []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &volumes) != nil || len(volumes) != 1 || volumes[0].Labels["dev.tyravex.service"] != id || volumes[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable SvenCoop fixture")
	}
	script := `from pathlib import Path
import json,secrets
base=Path('/app/project');receipt=json.loads(Path('/app/.tyravex-svencoop-install.json').read_bytes());assert receipt['game']=='svencoop'
(base/'owner-retained.txt').write_text('Original SvenCoop fixture 73531\n')
config=base/'svencoop/server.cfg';config.write_text(config.read_text()+'\nhostname "Tyravex SvenCoop Fixture"\nsv_password "'+secrets.token_hex(16)+'"\n')
print('SVENCOOP_ORIGINAL_FIXTURE_READY')`
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", svencoopRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SVENCOOP_ORIGINAL_FIXTURE_READY") {
		t.Fatal("SvenCoop fixture preparation failed", err, string(output))
	}
}
func verifySvenCoopApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, again bool) {
	t.Helper()
	script := `import hashlib,json,pathlib,socket,sys
base=pathlib.Path('/app/project');assert (base/'owner-retained.txt').read_text()=='Original SvenCoop fixture 73531\n'
receipt=json.loads(pathlib.Path('/app/.tyravex-svencoop-install.json').read_bytes());assert receipt['game']=='svencoop'
assert not list(base.rglob('*.mp3')) and not (base/'svencoop/sound').exists() and (base/'svencoop/cl_dlls/client.dll').is_file()
assert '/usr/lib/i386-linux-gnu/libcurl.so' in pathlib.Path('/proc/1/maps').read_text()
assert not (base/'svencoop/addons/reunion').exists()
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as sock:
 sock.settimeout(4);request=b'\xff\xff\xff\xffTSource Engine Query\0';address=('127.0.0.1',int(sys.argv[1]));sock.sendto(request,address);raw=sock.recv(2048)
 if raw[:5]==b'\xff\xff\xff\xffA':sock.sendto(request+raw[5:9],address);raw=sock.recv(2048)
assert raw[:5]==b'\xff\xff\xff\xffI';cursor=6
def text():
 global cursor
 end=raw.index(0,cursor);value=raw[cursor:end].decode();cursor=end+1;return value
name,map_name,folder,game=[text() for _ in range(4)];assert name=='Tyravex SvenCoop Fixture' and map_name=='stadium4' and folder=='svencoop'
cursor+=2;players,maximum,bots=raw[cursor:cursor+3];cursor+=3;kind,system,private,secure=raw[cursor:cursor+4];assert maximum==8 and private==1 and secure==1
print('SVENCOOP_STEAM_A2S_OWNER_FILES_OK')`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SVENCOOP_STEAM_A2S_OWNER_FILES_OK") {
		t.Fatal("SvenCoop application acceptance failed", err, string(output))
	}
	marker := fmt.Sprintf("TYRAVEX_SVENCOOP_MANAGER_%t", again)
	if err := m.consoleInput(ctx, containerName(id), "echo "+marker); err != nil {
		t.Fatal("SvenCoop console delivery failed", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "200", containerName(id)).CombinedOutput()
		if strings.Contains(string(logs), marker) {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("SvenCoop console execution was not confirmed")
	}
	t.Log("SVENCOOP_STEAM_A2S_OWNER_FILES_CONSOLE_OK")
}
func verifySvenCoopNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("SvenCoop quit did not exit normally")
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "300", containerName(id)).CombinedOutput()
	for _, fatal := range []string{"FATAL ERROR", "Segmentation fault", "Host_Error"} {
		if strings.Contains(string(logs), fatal) {
			t.Fatal("SvenCoop fatal marker")
		}
	}
	t.Log("SVENCOOP_NATIVE_QUIT_EXIT0_NO_OOM_OK")
}
