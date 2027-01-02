package installation

import (
	"context"
	"encoding/json"
	"fmt"
	nzpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/nzp"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func prepareNZPTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var volumes []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &volumes) != nil || len(volumes) != 1 || volumes[0].Labels["dev.tyravex.service"] != id || volumes[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable NZ:P fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project');(base/'owner-retained.txt').write_text('Original NZP fixture 73531\n')
(base/'nzp/nzp.rc').write_text('port 1234\nexec arbitrary.cfg\n')
(base/'nzp/.tyravex-managed.cfg').write_text('port 1234\n')
print('NZP_OWNER_FIXTURE_READY')`
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", nzpRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "NZP_OWNER_FIXTURE_READY") {
		t.Fatal("NZ:P fixture preparation failed", err, string(output))
	}
}
func verifyNZPApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int, again bool) {
	t.Helper()
	script := `import json,os,pathlib,socket,struct,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1])
assert (base/'owner-retained.txt').read_text()=='Original NZP fixture 73531\n'
settings=(base/'nzp/.tyravex-managed.cfg').read_text();assert 'port '+str(port)+'\n' in settings and '1234' not in settings
assert (base/'nzp/.tyravex-managed.cfg').stat().st_mode&0o077==0
assert (base/'nzp/nzp.rc').read_text()=='// Tyravex-managed dedicated startup.\nstuffcmds\n'
assert not os.access('/opt/tyravex/nzp/nzportable',os.W_OK)
identity=json.loads(pathlib.Path('/opt/tyravex/nzp/.tyravex-identity.json').read_bytes())
assert identity['engineCommit']=='e983e288e692a829f38b39d40b22e030a64840a0' and identity['cjsonCommit']=='6d9f2443ab071f86e5d9b43025a40929ec41c46c'
assert pathlib.Path('/opt/tyravex/nzp/source/src/LICENSE').is_file()
assert pathlib.Path('/opt/tyravex/nzp/source/corresponding-source/quakec.zip').is_file()
assert not any(p.suffix.lower() in {'.wav','.mp3','.ogg','.at3','.mid','.midi','.opus','.flac'} for p in base.rglob('*'))
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as sock:
 sock.settimeout(4);body=bytes([2])+b'QUAKE'+bytes([0,3]);sock.sendto(struct.pack('!I',0x80000000|(len(body)+4))+body,('127.0.0.1',port));reply=sock.recv(1024)
 fields=reply[5:].split(bytes([0]),3)
 assert reply[4]==131 and fields[1].decode().startswith('Tyravex') and fields[2]==b'ndu' and fields[3][0]==0 and fields[3][1]==4
(base/'nzp/.tyravex-managed.cfg').write_text('port 1234\n');(base/'nzp/nzp.rc').write_text('port 1234\nexec arbitrary.cfg\n')
print('NZP_NATIVE_UDP_ALLOCATED_CONFIG_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "NZP_NATIVE_UDP_ALLOCATED_CONFIG_OWNER_FILES_OK") {
		t.Fatal("NZ:P application boundary failed", err, string(out))
	}
	marker := fmt.Sprintf("TYRAVEX_NZP_MANAGER_%t", again)
	if err := manager.consoleInput(ctx, containerName(id), "echo "+marker); err != nil {
		t.Fatal("NZ:P console delivery failed", err)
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
		t.Fatal("NZ:P command execution unconfirmed")
	}
	t.Log("NZP_NATIVE_UDP_ALLOCATED_CONFIG_OWNER_FILES_CONSOLE_OK")
}
func verifyNZPNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("NZ:P quit did not exit normally")
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "300", containerName(id)).CombinedOutput()
	for _, fatal := range []string{"FATAL ERROR", "Segmentation fault", "Host_Error", "Host_EndGame", "Sys_Error"} {
		if strings.Contains(string(logs), fatal) {
			t.Fatal("NZ:P fatal marker")
		}
	}
	t.Log("NZP_NATIVE_QUIT_EXIT0_NO_OOM_OK")
}
