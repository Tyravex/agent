package installation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tyravex/agent/internal/games/nativearchive"
)

// The module is an original silent fixture supplied explicitly by the isolated test runner.
// Never download a campaign or silently populate a real owner's module directory.
func prepareNWNTestModule(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := os.ReadFile(os.Getenv("TYRAVEX_NWN_TEST_MODULE"))
	if err != nil || len(raw) > 65536 || !strings.HasPrefix(string(raw), "MOD V1.0") {
		t.Fatal("original NWN test module required")
	}
	script := `import base64,pathlib,sys
p=pathlib.Path('/app/project/user/modules');p.mkdir(parents=True,exist_ok=True)
f=p/'tyravex_test.mod';assert not f.exists();f.write_bytes(base64.b64decode(sys.argv[1]));f.chmod(0o600)
print('NWN_ORIGINAL_MODULE_STAGED')`
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--mount", "type=volume,source="+volumeName(id)+",target=/app", "--entrypoint", "python3", nativearchive.RuntimeImage, "-B", "-c", script, base64.StdEncoding.EncodeToString(raw)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "NWN_ORIGINAL_MODULE_STAGED") {
		t.Fatal("NWN isolated fixture staging failed", err, string(output))
	}
}

func verifyNWNApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, again bool) {
	t.Helper()
	if err := m.consoleInput(ctx, containerName(id), "status"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		raw, e := exec.CommandContext(ctx, "docker", "logs", containerName(id)).Output()
		if e != nil || strings.Contains(string(raw), "IsolatedNwnJoin1234") {
			t.Fatal("NWN private console boundary failed")
		}
		if strings.Contains(string(raw), "Server Name: Tyravex NWN Server") {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("NWN real native status response missing")
	}
	script := `import json,pathlib,sys
b=pathlib.Path('/app/project');again=sys.argv[1]=='true';p=int(sys.argv[2])
cfg=b/'user/nwn.ini';assert cfg.stat().st_mode&0o777==0o600 and '/outside' not in cfg.read_text()
marker=b/'.native-nwn/checkpoint.json';data=json.loads(marker.read_bytes());assert marker.stat().st_mode&0o777==0o600 and data['module']=='tyravex_test'
identity=b/'user/cryptographic_secret';assert identity.is_file() and identity.stat().st_size>0 and identity.stat().st_mode&0o777==0o600
tables=''.join(pathlib.Path('/proc/net/udp'+suffix).read_text() for suffix in ['', '6'])
ports=[int(line.split()[1].split(':')[1],16) for line in tables.splitlines() if line.strip() and line.split()[0]!='sl'];assert p in ports and p+9 not in ports
note=b/'owner-nwn-note.txt'
if again:
 assert note.read_text()=='preserve NWN owner data' and data['saved'] is True and not (b/'user/modules/tyravex_test.mod').exists()
 assert (b/'user/saves/000002 - tyravex/tyravex_test.sav').read_bytes()[:8]==b'MOD V1.0'
 assert 'keep=yes' in cfg.read_text()
else:
 note.write_text('preserve NWN owner data');(b/'user/modules/tyravex_test.mod').rename(b/'user/modules/tyravex_test.mod.retained')
 cfg.write_text(cfg.read_text()+'\n[Owner]\nkeep=yes\n');cfg.chmod(0o600)
print('NWN_REAL_STATUS_PORT_OWNER_PRIVATE_STATE_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.FormatBool(again), strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "NWN_REAL_STATUS_PORT_OWNER_PRIVATE_STATE_OK") {
		t.Fatal("NWN native state validation failed", err, string(out))
	}
	t.Log("NWN_REAL_STATUS_PORT_OWNER_PRIVATE_STATE_OK")
}

func verifyNWNNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("NWN native stop failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).Output()
	if err != nil || !strings.Contains(string(logs), "NATIVE_NWN_SAVE_CONFIRMED") || strings.Contains(string(logs), "IsolatedNwnJoin1234") {
		t.Fatal("NWN save acknowledgement/privacy missing")
	}
	t.Log("NWN_ACKNOWLEDGED_SAVE_EXIT0_NO_OOM_OK")
}
