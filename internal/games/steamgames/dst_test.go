package steamgames

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDSTManagedConfigurationAndPrivateToken(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated native configuration acceptance is opt-in")
	}
	var script string
	for _, name := range []string{"common.py", "bounded_file.py", "bounded_ini.py", "dont-starve-together.py"} {
		raw, err := configurationFiles.ReadFile("configuration/" + name)
		if err != nil {
			t.Fatal(err)
		}
		script += string(raw) + "\n"
	}
	script += `
import pathlib,shutil
base=pathlib.Path(tempfile.mkdtemp());root=base/'storage/DoNotStarveTogether/Tyravex'
os.environ.update(TYRAVEX_GAME_HOST_PORT='10999',LAN_ONLY='true',SERVER_NAME='Friends',MAX_PLAYERS='6')
configure_dst({},base)
def read(path):
 p=configparser.ConfigParser();p.read(path);return p
p=read(root/'cluster.ini');assert p['NETWORK']['offline_cluster']=='true' and p['NETWORK']['cluster_name']=='Friends'
assert p['SHARD']['shard_enabled']=='false'
p=read(root/'Master/server.ini');assert p['NETWORK']['server_port']=='10999' and p['STEAM']['authentication_port']=='11000' and p['STEAM']['master_server_port']=='11001'
token=root/'cluster_token.txt';assert token.read_text()=='' and stat.S_IMODE(token.stat().st_mode)==0o600
os.environ['LAN_ONLY']='false'
try:configure_dst({},base)
except ValueError:pass
else:raise AssertionError('online without owner token accepted')
assert read(root/'cluster.ini')['NETWORK']['offline_cluster']=='true'
os.environ['CLUSTER_TOKEN']='pds-g^TEST^dummy-test-token';configure_dst({},base)
assert token.read_text()=='pds-g^TEST^dummy-test-token' and read(root/'cluster.ini')['NETWORK']['offline_cluster']=='false'
target=root/'Master/server.ini';target.write_text('[NETWORK]\nserver_port=1\n[Custom]\nRule=preserved\n')
configure_dst({},base);assert read(target)['NETWORK']['server_port']=='10999' and read(target)['Custom']['rule']=='preserved'
token.unlink();outside=base/'outside';outside.write_text('unchanged');token.symlink_to(outside)
try:configure_dst({},base)
except OSError:pass
else:raise AssertionError('token symlink followed')
assert outside.read_text()=='unchanged'
token.unlink();os.mkfifo(token)
try:configure_dst({},base)
except ValueError:pass
else:raise AssertionError('token FIFO accepted')
token.unlink();token.write_bytes(b'X'*131073)
try:configure_dst({},base)
except ValueError:pass
else:raise AssertionError('oversized token accepted')
shutil.rmtree(base/'storage');(base/'storage').symlink_to(base,target_is_directory=True)
try:configure_dst({},base)
except OSError:pass
else:raise AssertionError('parent symlink followed')
os.environ['TYRAVEX_GAME_HOST_PORT']='32170'
try:configure_dst({},base)
except ValueError:pass
else:raise AssertionError('unsupported local game port accepted')
os.environ['TYRAVEX_GAME_HOST_PORT']='10999'
os.environ['CLUSTER_TOKEN']='invalid\ntoken'
try:configure_dst({},base)
except ValueError:pass
else:raise AssertionError('multiline token accepted')
print('DST_CONFIGURATION_OK')
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "128m", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "DST_CONFIGURATION_OK") {
		t.Fatalf("unsafe DST configuration: %v %s", err, output)
	}
}
