package steamgames

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestArcheanManagedConfiguration(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated native configuration acceptance is opt-in")
	}
	var script string
	for _, name := range []string{"common.py", "bounded_file.py", "bounded_ini.py", "archean.py"} {
		raw, err := configurationFiles.ReadFile("configuration/" + name)
		if err != nil {
			t.Fatal(err)
		}
		script += string(raw) + "\n"
	}
	script += `
import pathlib,shutil
base=pathlib.Path(tempfile.mkdtemp());root=base/'Archean-data/server'
os.environ.update(TYRAVEX_GAME_HOST_PORT='32170',SERVER_NAME='Tyravex test',MAX_PLAYERS='4',SERVER_PASSWORD='private-test-only')
configure_archean({},base);target=root/'server.ini'
def read():
 p=configparser.ConfigParser();p.read(target);return p
p=read();assert p['server']['server_public_name']=='Tyravex test' and p['server']['password']=='private-test-only'
assert p['server']['server_online']=='no' and p['server']['accept_remote_connections']=='yes'
assert p['game']['world']=='Tyravex' and p['networking']['listen_port']=='32170'
assert stat.S_IMODE(target.stat().st_mode)==0o600
target.write_text('[server]\nserver_online=yes\n[game]\nworld=ExistingWorld\n[networking]\nlisten_port=1\n[CustomOwner]\nRule=preserved\n')
configure_archean({},base);p=read();assert p['game']['world']=='ExistingWorld' and p['server']['server_online']=='yes' and p['networking']['listen_port']=='32170' and p['CustomOwner']['rule']=='preserved'
for raw in ['[server]\nname=a\n[SERVER]\nname=b\n','[DEFAULT]\npassword=leak\n[server]\nname=a\n','X'*131073]:
 target.write_text(raw)
 try:configure_archean({},base)
 except (ValueError,configparser.Error):pass
 else:raise AssertionError('unsafe INI accepted')
target.unlink();outside=base/'outside';outside.write_text('unchanged');target.symlink_to(outside)
try:configure_archean({},base)
except OSError:pass
else:raise AssertionError('symlink followed')
assert outside.read_text()=='unchanged'
target.unlink();os.mkfifo(target)
try:configure_archean({},base)
except ValueError:pass
else:raise AssertionError('FIFO accepted')
shutil.rmtree(base/'Archean-data');(base/'Archean-data').symlink_to(base,target_is_directory=True)
try:configure_archean({},base)
except OSError:pass
else:raise AssertionError('parent symlink followed')
print('ARCHEAN_CONFIGURATION_OK')
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "128m", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "ARCHEAN_CONFIGURATION_OK") {
		t.Fatalf("unsafe Archean configuration: %v %s", err, output)
	}
}
