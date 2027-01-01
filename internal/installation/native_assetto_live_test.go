package installation

import (
	"context"
	"encoding/json"
	assettoRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/assetto"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Original synthetic data exercises the real manager without distributing any car or track assets.
func prepareAssettoTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var volumes []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &volumes) != nil || len(volumes) != 1 || volumes[0].Labels["dev.tyravex.service"] != id || volumes[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable fixture volume")
	}
	script := `
import json,pathlib,math,struct
base=pathlib.Path('/app/project');assert not (base/'content/cars/fixture').exists()
assert (base/'README-TYRAVEX.txt').is_file() and not (base/'AssettoServer').exists()
files={'cfg/server_cfg.ini':'[SERVER]\nNAME=Owner config\nudp_port=1234\nTCP_PORT=1234\nHTTP_PORT=1235\nADMIN_PASSWORD=OwnerMustNotBecomeAdminPassword\nCLIENT_SEND_INTERVAL_HZ=20\nLOOP_MODE=1\nSUN_ANGLE=6\n[PRACTICE]\nINFINITE=1\n[DYNAMIC_TRACK]\nSESSION_START=95\n[WEATHER_0]\nGRAPHICS=3_clear_type=15\nBASE_TEMPERATURE_AMBIENT=18\nBASE_TEMPERATURE_ROAD=6\nVARIATION_AMBIENT=2\nVARIATION_ROAD=1\n',
'cfg/entry_list.ini':'[CAR_0]\nMODEL=fixture\nSKIN=fixture\nAI=auto\n[CAR_1]\nMODEL=fixture\nSKIN=fixture\nAI=auto\n',
'cfg/data_track_params.ini':'[fixture]\nNAME=Original fixture\nLATITUDE=0\nLONGITUDE=0\nTIMEZONE=UTC\n',
'cfg/extra.json':'{"ServerDescription":"Original isolated fixture","AiParams":{"TrafficDensity":0.5}}\n',
'content/cars/fixture/data.acd':'Original opaque fixture, not a game-compatible car archive.\n',
'content/tracks/fixture/data/surfaces.ini':'[SURFACE_0]\nKEY=ROAD\nFRICTION=1\n',
'owner-retained.txt':'Tyravex original fixture 73531\n','admins.txt':'76561198000000000\n'}
for path,text in files.items():
 p=base/path;p.parent.mkdir(parents=True,exist_ok=True);p.write_text(text)
ai=base/'content/tracks/fixture/ai';ai.mkdir()
points=[(100*math.cos(2*math.pi*i/400),0,100*math.sin(2*math.pi*i/400),100,1) for i in range(400)]
(ai/'fast_lane.ai').write_bytes(struct.pack('<ii',-1,len(points))+b''.join(struct.pack('<fffff',*p) for p in points))
print('ASSETTO_ORIGINAL_FIXTURE_PREPARED')`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", assettoRuntime.Image, "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ASSETTO_ORIGINAL_FIXTURE_PREPARED") {
		t.Fatalf("fixture preparation failed: %v %s", err, out)
	}
}

func verifyAssettoApplication(t *testing.T, ctx context.Context, id string, port int, again bool) {
	t.Helper()
	script := `
import configparser,json,os,pathlib,socket,sys,urllib.request,urllib.error
base=pathlib.Path('/app/project');private=pathlib.Path('/app/.native-assetto');port=int(sys.argv[1]);again=sys.argv[2]=='true';mode=sys.argv[3]
cfg=configparser.ConfigParser(interpolation=None);cfg.read(private/'cfg/server_cfg.ini')
assert cfg['SERVER']['TCP_PORT']==str(port) and cfg['SERVER']['UDP_PORT']==str(port) and cfg['SERVER']['HTTP_PORT']==str(port+1)
assert cfg['SERVER']['UDP_PLUGIN_LOCAL_PORT']=='0' and not cfg['SERVER']['UDP_PLUGIN_ADDRESS']
assert (private/'cfg/server_cfg.ini').stat().st_mode&0o077==0
extra=json.loads((private/'cfg/extra_cfg.yml').read_bytes());assert extra['UseSteamAuth'] and not extra['EnableACProSupport'] and not extra['EnableUPnP'] and extra['RconPort']==0 and extra['EnablePlugins']==[] and extra['EnableAi']==(mode=='AI')
assert cfg['SERVER']['ADMIN_PASSWORD']!=(base/'cfg/server_cfg.ini').read_text() and cfg['SERVER']['ADMIN_PASSWORD'] not in (base/'cfg/server_cfg.ini').read_text()
assert (base/'owner-retained.txt').read_text()=='Tyravex original fixture 73531\n' and (base/'admins.txt').read_text()=='76561198000000000\n'
assert (base/'content/cars/fixture/data.acd').read_text()=='Original opaque fixture, not a game-compatible car archive.\n'
assert not os.access('/opt/tyravex/assetto/AssettoServer',os.W_OK) and pathlib.Path('/opt/tyravex/assetto-source/src/LICENSE').is_file()
with urllib.request.urlopen('http://127.0.0.1:'+str(port+1)+'/INFO',timeout=4) as response:
 data=json.load(response);assert data['name'].startswith('Tyravex AssettoServer ') and data['track'].endswith('fixture') and data['port']==port and data['cport']==port+1
for method in ['GET','POST']:
 try:
  urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:'+str(port+1)+'/api/configuration',method=method),timeout=4)
  raise AssertionError('unauthenticated administrative endpoint allowed')
 except urllib.error.HTTPError as error:assert error.code==401
with socket.create_connection(('127.0.0.1',port),timeout=4):pass
if mode=='AI':assert any((base/'cache').glob('*.aic'))
public=base/'cfg/server_cfg.ini';public.write_text(public.read_text().replace('TCP_PORT=1234','TCP_PORT=7777'))
assert cfg['SERVER']['TCP_PORT']==str(port)
print('ASSETTO_NATIVE_POLICY_CONTENT_STATUS_OK')`
	mode := os.Getenv("TYRAVEX_ASSETTO_TEST_MODE")
	if mode == "" {
		mode = "FREEROAM"
	}
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again), mode).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ASSETTO_NATIVE_POLICY_CONTENT_STATUS_OK") {
		t.Fatalf("Assetto application boundary failed: %v %s", err, out)
	}
	t.Log("ASSETTO_NATIVE_POLICY_CONTENT_STATUS_OK")
}

func verifyAssettoNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode  int
		OOMKilled bool
		Running   bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 130 {
		t.Fatal("Assetto signal shutdown state was not confirmed")
	}
	started, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.StartedAt}}", containerName(id)).Output()
	if err != nil {
		t.Fatal(err)
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", "--since", strings.TrimSpace(string(started)), containerName(id)).Output()
	if err != nil || !strings.Contains(string(logs), "Server shutting down") || strings.Contains(string(logs), "Fatal exception occurred") || strings.Contains(string(logs), "Unhandled exception") {
		t.Fatal("Assetto application shutdown was not confirmed")
	}
	// Preserve the actual CLI signal exit; no blanket normalization of crashes or SIGKILL is allowed.
	t.Log("ASSETTO_NATIVE_STOP_SIGNAL130_NO_FATAL_NO_OOM_OK")
}
