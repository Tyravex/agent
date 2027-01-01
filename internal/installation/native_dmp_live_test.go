package installation

import (
	"context"
	"encoding/json"
	dmpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/dmp"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Test only the explicitly owned disposable service; no KSP client or production account is used.
func verifyDMPApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, again bool) {
	t.Helper()
	script := `
import json,pathlib,socket,struct,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1]);again=sys.argv[2]=='true'
private=pathlib.Path('/app/.native-dmp/Settings.txt');raw=private.read_text();assert private.stat().st_mode&0o077==0
assert 'gameMode='+sys.argv[3]+'\n' in raw
for value in ['address=0.0.0.0','supportIpv6=False','port='+str(port),'httpPort=0','modpackMode=NONE']:assert value+'\n' in raw
world=[line.strip() for line in (base/'Universe/subspace.txt').read_text().splitlines() if line.strip() and not line.startswith('#')]
assert len(world)==4 and world[0]==('7' if again else '0')
note=base/'Universe/tyravex-original-fixture.txt'
if again:assert note.read_text()=='Original Tyravex non-game fixture 73531\n' and float(world[2])>=73531
else:
 note.write_text('Original Tyravex non-game fixture 73531\n')
 (base/'Universe/Players/TyravexFixture.txt').write_text('Original offline test profile, not a game-client identity\n')
if again:
 for name in ['whitelisted-players.txt','admins.txt']:assert 'TyravexFixture' in (base/'Config'/name).read_text()
public=base/'Config/Settings.txt';public.write_text(public.read_text().replace('port='+str(port)+'\n','port=1234\n'));assert 'port='+str(port)+'\n' in private.read_text()
with socket.create_connection(('127.0.0.1',port),timeout=4) as connection:
 connection.settimeout(4);header=b''
 while len(header)<8:
  part=connection.recv(8-len(header));assert part;header+=part
 kind,length=struct.unpack('!ii',header);assert kind==1 and 0<length<8192
 body=b''
 while len(body)<length:
  part=connection.recv(length-len(body));assert part;body+=part
assert any(int(line.split()[1].split(':')[1],16)==port for line in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:])
listeners=[line.split()[1] for line in pathlib.Path('/proc/net/tcp').read_text().splitlines()[1:] if line.split()[3]=='0A']
assert all(int(value.split(':')[1],16)==port or value.startswith('0B00007F:') for value in listeners),'unexpected TCP listener'
assert not (base/'DMPServer.dll').exists() and not (base/'Plugins').exists() and not (base/'Config').is_symlink()
print('DMP_NATIVE_WORLD_PORTS_HANDSHAKE_PRIVATE_OK')
`
	mode := os.Getenv("TYRAVEX_DMP_TEST_GAME_MODE")
	if mode == "" {
		mode = "SANDBOX"
	}
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again), mode).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "DMP_NATIVE_WORLD_PORTS_HANDSHAKE_PRIVATE_OK") {
		t.Fatalf("DMP native boundary failed: %v %s", err, out)
	}

	for _, command := range []string{"/whitelist add TyravexFixture", "/admin add TyravexFixture"} {
		if err = m.consoleInput(ctx, containerName(id), command); err != nil {
			t.Fatal(err)
		}
	}
	moderation := `import pathlib,time
base=pathlib.Path('/app/project/Config');deadline=time.monotonic()+5
while True:
 if all((base/name).is_file() and 'TyravexFixture' in (base/name).read_text() for name in ['whitelisted-players.txt','admins.txt']):break
 assert time.monotonic()<deadline,'native moderation persistence missing'
 time.sleep(.1)
print('DMP_NATIVE_MODERATION_PERSISTED')`
	moderationOutput, e := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", moderation).CombinedOutput()
	if e != nil || !strings.Contains(string(moderationOutput), "DMP_NATIVE_MODERATION_PERSISTED") {
		t.Fatalf("DMP moderation check failed: %v %s", e, moderationOutput)
	}
	if err = m.consoleInput(ctx, containerName(id), "/countclients"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		logs, e := exec.CommandContext(ctx, "docker", "logs", "--tail", "40", containerName(id)).Output()
		if e == nil && strings.Contains(string(logs), "Command input: /countclients") {
			t.Log("DMP_NATIVE_WORLD_PORTS_HANDSHAKE_PRIVATE_OK")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("native console input missing")
}
func verifyDMPNormalExit(t *testing.T, ctx context.Context, id string, again bool) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode  int
		OOMKilled bool
		Running   bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("DMP normal native exit failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", "--tail", "40", containerName(id)).Output()
	if err != nil || !strings.Contains(string(logs), "Goodbye!") {
		t.Fatal("DMP native shutdown acknowledgement missing")
	}
	script := `
import pathlib,sys,time
base=pathlib.Path('/app/project');p=base/'Universe/subspace.txt';world=[line.strip() for line in p.read_text().splitlines() if line.strip() and not line.startswith('#')]
assert len(world)==4 and world[0]==('7' if sys.argv[1]=='true' else '0')
assert (base/'Universe/tyravex-original-fixture.txt').read_text()=='Original Tyravex non-game fixture 73531\n'
if sys.argv[1]=='false':p.write_text('7\n'+str(621355968000000000+int(time.time()*10000000))+'\n73531\n1\n')
print('DMP_NATIVE_PERSISTENT_SUBSPACE_CONFIRMED')
`
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--label", "dev.tyravex.task=egg-expansion-dmp-world-check", "--network", "none", "--memory", "128m", "--cpus", "1", "--pids-limit", "32", "--read-only", "--cap-drop", "ALL", "--user", "1000:1000", "--volume", "tyravex-data-"+id+":/app", "--entrypoint", "python3", dmpRuntime.Image, "-B", "-c", script, strconv.FormatBool(again)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "DMP_NATIVE_PERSISTENT_SUBSPACE_CONFIRMED") {
		t.Fatalf("DMP stopped universe check failed: %v %s", err, out)
	}
	t.Log("DMP_NATIVE_SAVED_STOP_EXIT0_NO_OOM_OK")
}
