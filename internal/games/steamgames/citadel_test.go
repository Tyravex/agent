package steamgames

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCitadelManagedConfigurationRejectsUnsafeFiles(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated native configuration acceptance is opt-in")
	}
	common, _ := configurationFiles.ReadFile("configuration/common.py")
	handler, _ := configurationFiles.ReadFile("configuration/citadel.py")
	helper, _ := configurationFiles.ReadFile("configuration/bounded_ini.py")
	boundary, _ := configurationFiles.ReadFile("configuration/bounded_file.py")
	script := string(common) + "\n" + string(boundary) + "\n" + string(helper) + "\n" + string(handler) + `
import pathlib,shutil
base=pathlib.Path(tempfile.mkdtemp());root=base/'Citadel/Saved/Config/LinuxServer'
os.environ['TYRAVEX_GAME_HOST_PORT']='32170';configure_citadel({},base)
def read(name):
 p=configparser.ConfigParser(interpolation=None);p.read(root/name);return p
p=read('Game.ini');secret=p['/Script/Citadel.SocialManager']['password']
assert re.fullmatch('[a-f0-9]{48}',secret)
assert p['UWorks']['connectionport']=='32170' and p['UWorks']['queryport']=='32171'
assert read('Engine.ini')['URL']['port']=='32170'
assert stat.S_IMODE((root/'Game.ini').stat().st_mode)==0o600
configure_citadel({},base);assert read('Game.ini')['/Script/Citadel.SocialManager']['password']==secret
(root/'Game.ini').write_text('[UWorks]\nConnectionPort=1\nQueryPort=2\n[/Script/Citadel.SocialManager]\nPassword=owner-changed-credential\n[Custom]\nOption=kept\n')
configure_citadel({},base);p=read('Game.ini');assert p['Custom']['option']=='kept'
assert p['UWorks']['connectionport']=='32170' and p['/Script/Citadel.SocialManager']['password']=='owner-changed-credential'
target=root/'Game.ini'
for raw in ['[UWorks]\nPort=1\n[uworks]\nPort=2','[DEFAULT]\nInherited=bad','X'*131073]:
 target.write_text(raw)
 try:configure_citadel({},base)
 except (ValueError,configparser.Error):pass
 else:raise AssertionError('unsafe INI accepted')
target.unlink();outside=base/'outside';outside.write_text('unchanged');target.symlink_to(outside)
try:configure_citadel({},base)
except OSError:pass
else:raise AssertionError('symlink followed')
assert outside.read_text()=='unchanged'
target.unlink();os.mkfifo(target)
try:configure_citadel({},base)
except ValueError:pass
else:raise AssertionError('FIFO accepted')
shutil.rmtree(base/'Citadel');(base/'Citadel').symlink_to(base,target_is_directory=True)
try:configure_citadel({},base)
except OSError:pass
else:raise AssertionError('parent symlink followed')
os.environ['TYRAVEX_GAME_HOST_PORT']='65535'
try:configure_citadel({},base)
except ValueError:pass
else:raise AssertionError('port overflow accepted')
print('CITADEL_CONFIGURATION_OK')
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "128m", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "CITADEL_CONFIGURATION_OK") {
		t.Fatalf("unsafe Citadel configuration: %v %s", err, output)
	}
}
