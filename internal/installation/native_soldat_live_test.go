package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func prepareSoldatTestContent(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	var volumes []struct{ Labels map[string]string }
	if err != nil || json.Unmarshal(raw, &volumes) != nil || len(volumes) != 1 || volumes[0].Labels["dev.tyravex.service"] != id || volumes[0].Labels["dev.tyravex.node"] != "egg-expansion-test-node" {
		t.Fatal("wrong disposable Soldat fixture")
	}
	script := `from pathlib import Path
base=Path('/app/project/soldatserver2.8.2_1.7.1-steam');(base/'owner-retained.txt').write_text('Original Soldat manager fixture\n')
p=base/'soldat.ini';p.write_text(p.read_text().replace('Port=23073','Port=1234'))
print('SOLDAT_OWNER_FIXTURE_READY')`
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--volume", volumeName(id)+":/app", "--entrypoint", "python3", "tyravex-steam-game-runtime:a42d62fd3bf4-v6", "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SOLDAT_OWNER_FIXTURE_READY") {
		t.Fatal("Soldat fixture preparation failed")
	}
}
func verifySoldatApplication(t *testing.T, ctx context.Context, id string, port int) {
	t.Helper()
	script := `import configparser,json,pathlib,socket,stat,sys,time
base=pathlib.Path('/app/project/soldatserver2.8.2_1.7.1-steam');port=int(sys.argv[1])
assert (base/'owner-retained.txt').read_text()=='Original Soldat manager fixture\n'
p=base/'soldat.ini';c=configparser.ConfigParser(interpolation=None);c.read(p)
assert int(c['NETWORK']['Port'])==port and c['NETWORK']['Lobby_Register']=='0' and c['NETWORK']['ASE_Register']=='0'
assert c['GAME']['GameStyle']=='3' and c['NETWORK']['Server_Name']=='Tyravex Soldat'
assert stat.S_IMODE(p.stat().st_mode)==0o600
assert (base/'maps/ctf_Ash.pms').is_file() and (base/'logs/kills').is_dir()
udp={int(line.split()[1].split(':')[1],16) for line in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:]}
tcp={int(line.split()[1].split(':')[1],16) for line in pathlib.Path('/proc/net/tcp').read_text().splitlines()[1:] if line.split()[3]=='0A'}
assert port in udp and port in tcp and port+10 in tcp and 1234 not in udp
with socket.create_connection(('127.0.0.1',port),timeout=4) as s:
 s.settimeout(4);greeting=s.recv(4096);s.sendall((c['NETWORK']['Admin_Password']+'\r\n').encode());reply=b''
 deadline=time.monotonic()+8
 while time.monotonic()<deadline and b'command of the server' not in reply:reply+=s.recv(4096)
 assert b'command of the server' in reply
 s.sendall(b'REFRESHX\r\n');refresh=b''
 deadline=time.monotonic()+8
 while time.monotonic()<deadline and (b'REFRESHX' not in refresh or b'ctf_Ash' not in refresh):refresh+=s.recv(16384)
 assert b'REFRESHX' in refresh and b'ctf_Ash' in refresh
# Simulate an owner edit before restart; the next launch must restore the allocation.
raw=p.read_text();p.write_text(raw.replace('Port='+str(port),'Port=1234'))
print('SOLDAT_AUTHENTICATED_MAP_PORTS_OWNER_FILES_OK')`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "SOLDAT_AUTHENTICATED_MAP_PORTS_OWNER_FILES_OK") {
		t.Fatal("Soldat application boundary failed", err, string(out))
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "300", containerName(id)).CombinedOutput()
	if strings.Contains(string(logs), "isolated-soldat-admin-password") {
		t.Fatal("Soldat test credential reached logs")
	}
	t.Log("SOLDAT_AUTHENTICATED_MAP_PORTS_OWNER_FILES_OK")
}
func verifySoldatNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode           int
		Running, OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("Soldat did not exit normally")
	}
	logs, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", "300", containerName(id)).CombinedOutput()
	if !strings.Contains(string(logs), "Shutting down server") || strings.Contains(string(logs), "File not open") || strings.Contains(string(logs), "Segmentation fault") {
		t.Fatal("Soldat shutdown or initialization failed")
	}
	t.Log("SOLDAT_NATIVE_SIGTERM_EXIT0_NO_OOM_OK")
}
