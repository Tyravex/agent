package nativearchive

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFactorioPreservesSavesModsAndPrivateCredentials(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration tests are opt-in")
	}
	recipe, _ := Lookup("tyravex.factorio.vanilla")
	raw, _ := json.Marshal(recipe)
	script := strings.Split(LauncherFor(recipe), "if __name__ == ")[0] + `
import tempfile,zipfile,stat
root=Path(tempfile.mkdtemp());project=root/'project';recipe=json.loads(sys.argv[1])
binary=project/recipe['binary'];binary.parent.mkdir(parents=True);binary.write_bytes(b'not executed');directory=project/recipe['directory']
calls=[]
def create(args,**kwargs):
 assert args[0]==str(binary) and '--create' in args and kwargs['timeout']==120
 assert kwargs['pass_fds'] and 'shell' not in kwargs
 with zipfile.ZipFile(args[-1],'w') as archive:archive.writestr('level.dat',b'fixture')
 calls.append(args)
subprocess.run=create
os.environ.update(TYRAVEX_GAME_HOST_PORT='34198',SERVER_NAME='name ";bad',SERVER_PASSWORD='dummy-game-password',LAN_ONLY='true',FACTORIO_USERNAME='',FACTORIO_TOKEN='')
os.execv=lambda binary,args: print(json.dumps(args))
launch(recipe);assert len(calls)==1
world=directory/'userdata/saves/Tyravex.zip';before=world.read_bytes()
mods=directory/'userdata/mods/mod-list.json';assert json.loads(mods.read_bytes())['mods'][0]['enabled']
custom=b'{"mods":[{"name":"base","enabled":true},{"name":"owner-mod","enabled":true}]}'
mods.write_bytes(custom)
launch(recipe);assert len(calls)==1 and world.read_bytes()==before and mods.read_bytes()==custom
settings=root/'.native-factorio/server-settings.json'
data=json.loads(settings.read_bytes());assert data['game_password']=='dummy-game-password' and data['require_user_verification'] is True and not data['visibility']['public']
assert stat.S_IMODE(settings.stat().st_mode)==0o600 and not list(world.parent.glob('.tyravex-new-*'))
os.environ.update(LAN_ONLY='false',FACTORIO_USERNAME='owner',FACTORIO_TOKEN='dummy-account-token')
launch(recipe);data=json.loads(settings.read_bytes());assert data['visibility']['public'] and data['token']=='dummy-account-token' and data['require_user_verification']
world.unlink();world.symlink_to(binary)
try:launch(recipe)
except ValueError:pass
else:raise AssertionError('unsafe save path accepted')
assert len(calls)==1 and binary.read_bytes()==b'not executed'
print('FACTORIO_PRIVATE_CONFIGURATION_OK')
`
	script = strings.Replace(script, `base = Path("/app/project").resolve(strict=True)`, `base = project.resolve(strict=True)`, 1)
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--entrypoint", "python3", RuntimeImage, "-c", script, string(raw)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "FACTORIO_PRIVATE_CONFIGURATION_OK") || strings.Contains(string(out), "dummy-game-password") || strings.Contains(string(out), "dummy-account-token") {
		t.Fatalf("Factorio configuration failed: %v %s", err, out)
	}
}
