package nativearchive

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDDNetKeepsManagedSettingsAndPrivateCredentials(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration tests are opt-in")
	}
	recipe, _ := Lookup("tyravex.ddnet.vanilla")
	raw, _ := json.Marshal(recipe)
	script := strings.Split(LauncherFor(recipe), "if __name__ == ")[0] + `
import tempfile,stat
root=Path(tempfile.mkdtemp());project=root/'project'
recipe=json.loads(sys.argv[1]);binary=project/recipe['binary'];binary.parent.mkdir(parents=True);binary.write_bytes(b'not executed')
os.environ.update(TYRAVEX_GAME_HOST_PORT='65535',SERVER_NAME='name ";sv_port 1',RCON_PASSWORD='')
os.execv=lambda binary,args: print(json.dumps(args))
launch(recipe)
target=root/'.native-ddnet/managed.cfg';before=target.read_bytes()
assert b'sv_port 65535\n' in before and b'sv_register 0\n' in before
assert b'sv_name "name \\\";sv_port 1"' in before
assert stat.S_IMODE(target.stat().st_mode)==0o600
assert b'add_path '+str(binary.parent/'userdata').encode() in (binary.parent/'storage.cfg').read_bytes()
assert before.index(b'sv_map Tutorial') < before.index(b'exec autoexec_server.cfg') < before.index(b'sv_port 65535')
launch(recipe);assert target.read_bytes()==before
os.environ['RCON_PASSWORD']='ab'*24
launch(recipe);assert b'sv_rcon_password "'+b'ab'*24+b'"' in target.read_bytes()
os.environ['RCON_PASSWORD']=''
launch(recipe);assert target.read_bytes()==before
assert (root/'.native-ddnet/rcon.key').read_bytes() not in b'ab'*24

assert not (root/'.native-assaultcube').exists()
target.unlink();target.symlink_to(binary)
try:launch(recipe)
except OSError:pass
else:raise AssertionError('unsafe private config accepted')
assert binary.read_bytes()==b'not executed'
print('DDNET_PRIVATE_CONFIGURATION_OK')
`
	script = strings.Replace(script, `base = Path("/app/project").resolve(strict=True)`, `base = project.resolve(strict=True)`, 1)
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--entrypoint", "python3", RuntimeImage, "-c", script, string(raw)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "DDNET_PRIVATE_CONFIGURATION_OK") {
		t.Fatalf("DDNet configuration failed: %v %s", err, out)
	}
}
