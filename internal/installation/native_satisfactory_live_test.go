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

// Verify the installed manager runtime, its saved world and authorized local HTTPS control.
func verifySatisfactoryApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	const script = `import pathlib,json,ssl,http.client,sys
b=pathlib.Path('/app/project');root=b.parent;port=int(sys.argv[1]);state=root/'.satisfactory/state.json';control=json.loads(state.read_bytes())
assert state.stat().st_mode&0o777==0o600 and control['stage']=='ready'
cert=b/'FactoryGame/Certificates/cert_chain.pem';key=cert.with_name('private_key.pem');assert key.stat().st_mode&0o777==0o600
ctx=ssl.create_default_context(cafile=str(cert));assert ctx.check_hostname and ctx.verify_mode==ssl.CERT_REQUIRED
def call(function):
 c=http.client.HTTPSConnection('localhost',port,context=ctx,timeout=5);c.request('POST','/api/v1/',json.dumps({'function':function,'data':{}}),{'Content-Type':'application/json','Authorization':'Bearer '+control['token']});response=c.getresponse();value=json.loads(response.read(1048576));c.close();assert response.status==200 and 'errorCode' not in value;return value['data']
game=call('QueryServerState')['serverGameState'];assert game['isGameRunning'] and game['activeSessionName']=='Tyravex' and game['playerLimit']==4 and game['numConnectedPlayers']==0
ports={}
for proto in ['tcp','udp']:
 ports[proto]={int(row.split()[1].split(':')[1],16) for suffix in ['','6'] for row in pathlib.Path('/proc/net/'+proto+suffix).read_text().splitlines()[1:] if proto=='udp' or row.split()[3]=='0A'}
assert port in ports['udp'] and {port,port+1}<=ports['tcp']
saves=list((root/'.steam-home/.config/Epic/FactoryGame/Saved/SaveGames/server').glob('*.sav'));assert saves and all(p.stat().st_size>10000 for p in saves)
native=[]
for p in pathlib.Path('/proc').glob('[0-9]*/cmdline'):
 try:args=p.read_bytes().split(bytes([0]))
 except (OSError,ProcessLookupError):continue
 if args and args[0].endswith(b'/Engine/Binaries/Linux/FactoryServer-Linux-Shipping'):native.append(args)
assert len(native)==1 and all(b'IsolatedSatisfactoryAdmin1234' not in arg and b'IsolatedSatisfactoryJoin1234' not in arg for arg in native[0])
marker=b/'owner-note.txt'
if sys.argv[2]=='true':assert marker.read_text()=='preserve Satisfactory owner data' and (root/'.steam-home/.config/Epic/FactoryGame/Saved/SaveGames/server/TyravexPanelStop.sav').is_file()
else:marker.write_text('preserve Satisfactory owner data')
print('SATISFACTORY_TLS_WORLD_PORTS_OWNER_OK')
`
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
		if err == nil && strings.Contains(string(out), "SATISFACTORY_TLS_WORLD_PORTS_OWNER_OK") {
			t.Log("SATISFACTORY_TLS_WORLD_PORTS_OWNER_OK")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("native Satisfactory TLS, world, allocation or retained data not verified")
}
func verifySatisfactoryNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		OOMKilled bool
		ExitCode  int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("native Satisfactory authenticated shutdown failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || strings.Contains(string(logs), "IsolatedSatisfactoryAdmin1234") || strings.Contains(string(logs), "IsolatedSatisfactoryJoin1234") {
		t.Fatal("Satisfactory credential isolation failed")
	}
	t.Log("SATISFACTORY_API_STOP0_NO_OOM_OK")
}
