package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Test the real application and backup archive, not an echoed console command.
// A game-client join, planet generation and gameplay require the matching client mod.
func verifyRimWorldTogetherApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	for _, command := range []struct{ input, receipt string }{{"getversion", "Your server version is 26.12.24.1"}, {"list", "Connected players: [0]"}, {"backup", "Server_"}} {
		since := time.Now().UTC().Format(time.RFC3339Nano)
		if err := m.consoleInput(ctx, containerName(id), command.input); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
			if strings.Contains(string(logs), command.receipt) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("Together command receipt missing: " + command.input)
			}
			time.Sleep(time.Second)
		}
	}
	script := `import hashlib,json,pathlib,stat,sys,zipfile
root=pathlib.Path('/app/project');path=root/'Configs/ServerConfig.json';raw=json.loads(path.read_bytes());port=int(sys.argv[1])
assert raw['Port']==port and raw['IP']=='0.0.0.0' and raw['MaxPlayers']==8
assert not raw['UseUPnP'] and not raw['EnableServerBrowser'] and not raw['EnableServerTelemetry']
assert not json.loads((root/'Configs/Actions/Market.json').read_bytes())['UseGlobalServer']
pwd=root/'Configs/PasswordConfig.bin';password=json.loads(pwd.read_bytes())
assert password['File']['HashedPassword']==hashlib.sha256(b'isolated-dummy-rwt-password').hexdigest().upper()
assert stat.S_IMODE(path.stat().st_mode)==stat.S_IMODE(pwd.stat().st_mode)==0o600
backups=list((root/'Backups/Servers').glob('Server_*.zip'));assert backups
with zipfile.ZipFile(max(backups,key=lambda p:p.stat().st_mtime)) as z:
 assert z.testzip() is None and 'Configs/ServerConfig.json' in z.namelist() and 'Configs/PasswordConfig.bin' in z.namelist()
 assert all(not pathlib.PurePosixPath(i.filename).is_absolute() and '..' not in pathlib.PurePosixPath(i.filename).parts for i in z.infolist())
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and raw['Description']=='owner description'
else:marker.write_text('persistent owner data')
raw.update(Port=1,UseUPnP=True,EnableServerBrowser=True,EnableServerTelemetry=True,Description='owner description');path.write_text(json.dumps(raw))
print('RWT_CONSOLE_BACKUP_AND_ALLOCATION_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "RWT_CONSOLE_BACKUP_AND_ALLOCATION_OK") {
		t.Fatal(err, string(output))
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	metadata, _ := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .Config.Cmd}}", containerName(id)).CombinedOutput()
	if strings.Contains(string(logs)+string(metadata), "isolated-dummy-rwt-password") {
		t.Fatal("private credential leaked")
	}
	t.Log("RWT_CONSOLE_BACKUP_AND_ALLOCATION_OK")
}
func verifyRimWorldTogetherNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(output)) != "0 false false" {
		t.Fatal("Together quit did not finish normally", err, string(output))
	}
	t.Log("RWT_QUIT_EXIT_ZERO_NO_OOM_OK")
}
