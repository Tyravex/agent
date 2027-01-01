package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func verifyLongvinterApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	const script = `import pathlib,json,sys
b=pathlib.Path('/app/project');c=b/'Longvinter/Saved/Config/LinuxServer';p=c/'Game.ini';p=p if p.is_file() else c/'Game.ini.backup'
text=p.read_text();assert 'ServerName=Tyravex Longvinter' in text and 'Password=IsolatedLongvinter1234' in text and 'RestartTime24h=-1' in text
for p in [p,b/'.tyravex-longvinter/Engine.ini.backup']:assert p.stat().st_mode&0o777==0o600
ports=[int(l.split()[1].split(':')[1],16) for suffix in ['','6'] for l in pathlib.Path('/proc/net/udp'+suffix).read_text().splitlines()[1:]]
assert int(sys.argv[1]) in ports
saved=b/'Longvinter/Saved/SaveGames';files=list(saved.glob('*.sav'));assert len(files)>=8 and all(p.open('rb').read(4)==b'GVAS' for p in files)
note=saved/'tyravex-owner-note.txt'
if sys.argv[2]=='true':assert note.read_text()=='preserve owner saved data'
else:note.write_text('preserve owner saved data')
print('LONGVINTER_PRIVATE_SAVES_ASSIGNED_UDP_OK')
`
	for time.Now().Before(deadline) {
		result, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(result), "LONGVINTER_PRIVATE_SAVES_ASSIGNED_UDP_OK") {
			t.Log("LONGVINTER_PRIVATE_SAVES_ASSIGNED_UDP_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("private saved state, engine restoration or assigned UDP not verified")
}
func verifyLongvinterNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 130 {
		t.Fatal("native SIGINT cleanup failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(logs), "LogExit: Exiting.") || !strings.Contains(string(logs), "Shutdown handler: cleanup.") || strings.Contains(string(logs), "IsolatedLongvinter1234") {
		t.Fatal("native cleanup or credential isolation not verified")
	}
	t.Log("LONGVINTER_SIGINT130_ENGINE_CLEANUP_NO_OOM_OK")
}
