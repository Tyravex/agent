package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Real native console and SQLite persistence complement allocated listener checks.
// This does not claim a licensed GTA client join or arbitrary custom-resource compatibility.
func verifyMTAApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	since := time.Now().UTC().Format(time.RFC3339Nano)
	if err := m.consoleInput(ctx, containerName(id), "sver"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
		if strings.Contains(string(logs), "MTA:SA Server v1.6-release-24159") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("MTA native version receipt absent")
		}
		time.Sleep(time.Second)
	}
	script := `import pathlib,sqlite3,stat,sys,xml.etree.ElementTree as ET
root=pathlib.Path('/app/project/multitheftauto_linux_x64');path=root/'mods/deathmatch/mtaserver.conf';tree=ET.fromstring(path.read_bytes());port=int(sys.argv[1])
assert tree.findtext('serverport')==str(port) and tree.findtext('httpport')==str(port+2) and tree.findtext('serverip')=='0.0.0.0' and tree.findtext('ase')=='0' and tree.findtext('maxplayers')=='8'
assert tree.findtext('password')=='isolated-dummy-mta-password' and stat.S_IMODE(path.stat().st_mode)==0o600
assert not tree.findtext('logfile') and not tree.findtext('scriptdebuglogfile') and not tree.findtext('authfile')
assert not (root/'mods/deathmatch/logs/server.log').exists()
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and tree.findtext('owner_email_address')=='owner@example.test'
else:marker.write_text('persistent owner data')
for name,value in [('serverport','1'),('httpport','2'),('ase','1'),('owner_email_address','owner@example.test')]:
 node=tree.find(name)
 if node is None:node=ET.SubElement(tree,name)
 node.text=value
path.write_bytes(ET.tostring(tree,encoding='utf-8'))
db=root/'mods/deathmatch/internal.db';assert db.is_file()
with sqlite3.connect('file:'+str(db)+'?mode=ro',uri=True) as connection:assert connection.execute('PRAGMA quick_check').fetchone()==('ok',)
import urllib.request,urllib.error
for relative in ['/mods/deathmatch/mtaserver.conf','/mods/deathmatch/internal.db']:
 try:response=urllib.request.urlopen('http://127.0.0.1:'+str(port+2)+relative,timeout=3)
 except urllib.error.HTTPError as error:response=error
 with response:
  body=response.read(65537);assert len(body)<=65536 and response.code in (401,403,404)
  assert b'isolated-dummy-mta-password' not in body
print('MTA_CONSOLE_SQLITE_AND_ALLOCATION_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "MTA_CONSOLE_SQLITE_AND_ALLOCATION_OK") {
		t.Fatal(err, string(output))
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	metadata, _ := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .Config.Cmd}}", containerName(id)).CombinedOutput()
	if strings.Contains(string(logs)+string(metadata), "isolated-dummy-mta-password") {
		t.Fatal("join secret leaked")
	}
	t.Log("MTA_CONSOLE_SQLITE_AND_ALLOCATION_OK")
}
func verifyMTANormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(output)) != "0 false false" {
		t.Fatal("MTA shutdown did not finish normally", err, string(output))
	}
	started, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.StartedAt}}", containerName(id)).Output()
	if err != nil {
		t.Fatal(err)
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--since", strings.TrimSpace(string(started)), containerName(id)).CombinedOutput()
	if !strings.Contains(string(logs), "Closing SQLite3 database") {
		t.Fatal("MTA SQLite shutdown receipt absent")
	}
	t.Log("MTA_SHUTDOWN_SQLITE_EXIT_ZERO_NO_OOM_OK")
}
