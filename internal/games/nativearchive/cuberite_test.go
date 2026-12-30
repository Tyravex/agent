package nativearchive

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCuberitePreservesRepeatedWorldsAndEnforcesSinglePort(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration tests are opt-in")
	}
	recipe, _ := Lookup("tyravex.cuberite.vanilla")
	raw, _ := json.Marshal(recipe)
	script := strings.Split(LauncherFor(recipe), "if __name__ == ")[0] + `
import tempfile,stat
root=Path(tempfile.mkdtemp());project=root/'project';project.mkdir();recipe=json.loads(sys.argv[1])
binary=project/'Cuberite';binary.write_bytes(b'not executed');target=project/'settings.ini';web=project/'webadmin.ini'
owner='; owner comment\n[Worlds]\nDefaultWorld=owner\nWorld=owner\nWorld=second\n[Plugins]\nCore=1\nOwnerPlugin=1\n[server]\nPorts=1,2\nPort=3\nPortsIPv6=4\nMaxPlayers=1\n[Authentication]\nAuthenticate=0\n[RCON]\nEnabled=1\n[Query]\nEnabled=1\n'
target.write_text(owner);web.write_text('[User:owner]\nPassword=owner-fixture\n[WebAdmin]\nEnabled=1\nPorts=8080\n')
os.environ.update(TYRAVEX_GAME_HOST_PORT='25566',SERVER_NAME='name \u2028 [owner]',MAX_PLAYERS='24');calls=[];os.execv=lambda binary,args:calls.append(args)
launch(recipe);actual=target.read_text();assert '[Worlds]\nDefaultWorld=owner\nWorld=owner\nWorld=second\n' in actual
assert '[Plugins]\nCore=1\nOwnerPlugin=1\n' in actual and '; owner comment' in actual
assert 'Ports=25566' in actual and 'Port=3' not in actual and 'PortsIPv6=4' not in actual and 'MaxPlayers=24' in actual
assert '[Server]' in actual and 'Authenticate=1' in actual and actual.count('Enabled=0')==2
assert 'Enabled=0' in web.read_text() and 'Password=owner-fixture' in web.read_text() and stat.S_IMODE(web.stat().st_mode)==0o600
launch(recipe);assert 'World=second' in target.read_text() and len(calls)==2 and '--detached' in calls[0] and '--no-output-buffering' in calls[0]
for invalid in [b'[Server]\nPorts=1\n[server]\nPorts=2',b'[bad\nPorts=1',b'\xff',b'x'*131073]:
 target.write_bytes(invalid)
 try:launch(recipe)
 except (ValueError,OSError,UnicodeError):pass
 else:raise AssertionError('unsafe owner INI accepted')
 assert target.read_bytes()==invalid
target.unlink();target.symlink_to(binary)
try:launch(recipe)
except OSError:pass
else:raise AssertionError('linked INI accepted')
assert binary.read_bytes()==b'not executed'
print('CUBERITE_CONFIGURATION_OK')
`
	script = strings.Replace(script, `base = Path("/app/project").resolve(strict=True)`, `base = project.resolve(strict=True)`, 1)
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--entrypoint", "python3", RuntimeImage, "-c", script, string(raw)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "CUBERITE_CONFIGURATION_OK") {
		t.Fatalf("Cuberite configuration failed: %v %s", err, out)
	}
}
