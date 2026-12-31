package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Real A2S/INI/listener checks intentionally do not claim authenticated client joins.
func verifySandstormApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import configparser,json,pathlib,socket,stat,sys
root=pathlib.Path('/app/project');directory=root/'Insurgency/Saved/Config/LinuxServer';path=directory/'Game.ini';p=configparser.ConfigParser();p.read(path);port=int(sys.argv[1])
assert p['Rcon']['bEnabled']=='False' and p['Rcon']['bAllowConsoleCommands']=='False' and 'password' not in p['Rcon']
assert p['/Script/Insurgency.INSGameMode']['ServerHostname']=='Tyravex Sandstorm'
assert stat.S_IMODE(path.stat().st_mode)==0o600
e=configparser.ConfigParser();e.read(directory/'Engine.ini');assert e['Core.Log']['LogPros']=='off' and e['OnlineSubsystem']['bHasVoiceEnabled']=='False'
rows=[row.split() for row in pathlib.Path('/proc/net/udp').read_text().splitlines()[1:]]
for number in [port,port+1]:assert any(row[1]=='00000000:'+format(number,'04X') for row in rows)
assert not any(row.split()[3]=='0A' for row in pathlib.Path('/proc/net/tcp').read_text().splitlines()[1:]),'unexpected TCP management listener'
q=bytes([255,255,255,255,84])+b'Source Engine Query'+bytes([0]);s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.settimeout(4);endpoint=('127.0.0.1',port+1);s.sendto(q,endpoint);d=s.recv(65535)
if d[4]==65:s.sendto(q+d[5:9],endpoint);d=s.recv(65535)
assert d[:5]==bytes([255,255,255,255,73]);offset=6;result={}
for key in ['name','map','folder','game']:
 end=d.index(0,offset);result[key]=d[offset:end].decode();offset=end+1
assert result==dict(name='Tyravex Sandstorm',map='Farmhouse',folder='sandstorm',game='Insurgency: Sandstorm'),result
assert d[offset+3]==8,('wrong A2S human slot limit',d[offset+3])
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and p['Owner']['Rule']=='keep-me'
else:marker.write_text('persistent owner data')
print('SANDSTORM_A2S_PORTS_PRIVACY_OWNER_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SANDSTORM_A2S_PORTS_PRIVACY_OWNER_PERSISTENCE_OK") {
		t.Fatal(err, string(output))
	}
	t.Log("SANDSTORM_A2S_PORTS_PRIVACY_OWNER_PERSISTENCE_OK")
	output, err = exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || strings.Contains(string(output), "serverContext") || strings.Contains(string(output), "LogPros: SDK:") {
		t.Fatal("vendor SDK backend context appeared in logs")
	}
}
func verifySandstormNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(output)) != "143 false false" {
		t.Fatal("Sandstorm SIGTERM did not finish normally", err, string(output))
	}
	output, err = exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Shutdown handler: cleanup.") || strings.Contains(string(output), "Fatal error!") {
		t.Fatal("native shutdown receipt absent or crash occurred")
	}
	t.Log("SANDSTORM_SIGTERM_143_NO_OOM_CLEANUP_OK")
}

// Unreal persists its loaded INI on shutdown. Seed owner edits only while stopped,
// matching the supported user workflow rather than racing the vendor's writer.
func prepareSandstormOwnerRestart(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	script := `import configparser,pathlib
root=pathlib.Path('/app/project');directory=root/'Insurgency/Saved/Config/LinuxServer';path=directory/'Game.ini'
p=configparser.ConfigParser();p.read(path);e=configparser.ConfigParser();e.read(directory/'Engine.ini')
# Keep one owner field while deliberately corrupting managed fields for restart.
if not p.has_section('Owner'):p.add_section('Owner')
p['Owner']['Rule']='keep-me';p['Rcon']['bEnabled']='True';p['Rcon']['Password']='isolated-review-dummy'
with path.open('w') as stream:p.write(stream)
e['URL']['Port']='1';e['Core.Log']['LogPros']='all'
with (directory/'Engine.ini').open('w') as stream:e.write(stream)

print('SANDSTORM_STOPPED_OWNER_EDITS_SEEDED')
`
	image, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.Config.Image}}", containerName(id)).Output()
	if err != nil {
		t.Fatal(err)
	}
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "128m", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--user", "1000:1000", "--label", "dev.tyravex.task=egg-expansion-sandstorm-seed", "--mount", "type=volume,source="+volumeName(id)+",target=/app", "--entrypoint", "python3", strings.TrimSpace(string(image)), "-B", "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "SANDSTORM_STOPPED_OWNER_EDITS_SEEDED") {
		t.Fatal("stopped owner configuration seeding failed", err, string(output))
	}
}
