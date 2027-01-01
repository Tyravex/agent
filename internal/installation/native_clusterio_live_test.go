package installation

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Only the explicitly owned disposable service is queried; no production credential enters Go output.
func verifyClusterioApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	script := `
import json,os,pathlib,ssl,subprocess,sys,urllib.request
core=pathlib.Path('/app/.native-clusterio');dist=pathlib.Path('/opt/tyravex/clusterio');node=dist/'node-v24.24.0-linux-x64/bin/node';app=dist/'app';port=sys.argv[1];again=sys.argv[2]=='true'
env=dict(os.environ,PATH=str(node.parent)+':'+os.environ['PATH'],HOME=str(core),NODE_EXTRA_CA_CERTS=str(core/'tls-certificate.pem'));config=core/'config-ctl.json'
def ctl(*args,owner=False):
 c=core/'viewer.json' if owner else config
 return subprocess.run([str(node),str(app/'node_modules/@clusterio/ctl/dist/node/ctl.js'),'--config',str(c),'--plugin-list',str(core/'plugins.json'),'--log-level','fatal',*args],cwd=core,env=env,capture_output=True,timeout=45)
def good(*args):
 p=ctl(*args);assert p.returncode==0,'native test CLI failed';return p.stdout
with urllib.request.urlopen('https://127.0.0.1:'+str(int(port)+1)+'/',context=ssl.create_default_context(cafile=str(core/'tls-certificate.pem')),timeout=3) as response:assert response.status==200
assert json.loads(ctl('--output','json','instance','list',owner=True).stdout)[0]['id']==1
for args in [('instance','create','Not allowed'),('instance','config','set','1','factorio.game_port','1234'),('controller','config','set','controller.http_port','1234'),('instance','stop','1'),('instance','send-rcon','1','/silent-command rcon.print(game.tick)')]:
 p=ctl(*args,owner=True);assert p.returncode!=0,'operator changed protected configuration'
if not again:good('instance','send-rcon','1','/silent-command storage.tyravex_clusterio_acceptance=73531; rcon.print(storage.tyravex_clusterio_acceptance)')
assert b'73531' in good('instance','send-rcon','1','/silent-command rcon.print(storage.tyravex_clusterio_acceptance)').splitlines()
for leaf in ['config-controller.json','config-host.json','config-ctl.json','viewer.json','installation.json']:assert (core/leaf).stat().st_mode&0o077==0
assert not list(pathlib.Path('/app/project/instances').rglob('config*.json')) and not list(pathlib.Path('/app/project/instances').rglob('server-settings.json')),'native secrets entered editable project'
access=pathlib.Path('/app/project/clusterio-access.json');assert access.stat().st_mode&0o077==0 and json.loads(access.read_bytes())['user']=='service-viewer'
udp=pathlib.Path('/proc/net/udp').read_text();assert any(int(line.split()[1].split(':')[1],16)==int(port) for line in udp.splitlines()[1:])
tcp=pathlib.Path('/proc/net/tcp').read_text().splitlines()[1:];listeners=[line.split()[1] for line in tcp if line.split()[3]=='0A'];assert any(x.startswith('0100007F:') for x in listeners),'private loopback RCON missing'
assert all(x.split(':')[0].endswith('7F') or int(x.split(':')[1],16)==int(port)+1 for x in listeners),'unexpected public TCP listener: '+str(listeners)
if again:
 good('instance','stop','1')
print('CLUSTERIO_NATIVE_AUTH_WORLD_PORTS_PRIVATE_OK')
`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "CLUSTERIO_NATIVE_AUTH_WORLD_PORTS_PRIVATE_OK") {
		t.Fatalf("Clusterio acceptance failed: %v %s", err, out)
	}
	t.Log("CLUSTERIO_NATIVE_AUTH_WORLD_PORTS_PRIVATE_OK")
}
func verifyClusterioNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	out, err := exec.CommandContext(ctx, "docker", "inspect", "--format", `{{.State.ExitCode}} {{.State.OOMKilled}}`, containerName(id)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "0 false" {
		t.Fatalf("Clusterio abnormal native exit: %v %s", err, out)
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", "--tail", "50", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(logs), "CLUSTERIO_STACK_STOPPED") {
		t.Fatal("missing current acknowledged Clusterio shutdown")
	}
	t.Log("CLUSTERIO_SAVED_STOP_EXIT0_NO_OOM_OK")
}
