package nativearchive

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestKissMPPreservesOwnerConfigurationAndEnforcesAllocation(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration tests are opt-in")
	}
	recipe, _ := Lookup("tyravex.kissmp.vanilla")
	raw, _ := json.Marshal(recipe)
	script := strings.Split(LauncherFor(recipe), "if __name__ == ")[0] + `
import tempfile,stat
root=Path(tempfile.mkdtemp());project=root/'project';recipe=json.loads(sys.argv[1])
binary=project/recipe['binary'];binary.parent.mkdir(parents=True);binary.write_bytes(b'not executed');directory=project/recipe['directory']
os.environ.update(TYRAVEX_GAME_HOST_PORT='3699',SERVER_NAME='name "; harmless',MAX_PLAYERS='12',LAN_ONLY='true')
calls=[];os.execv=lambda binary,args:calls.append(args)
launch(recipe);target=directory/'config.json';settings=json.loads(target.read_bytes())
assert settings['port']==3699 and settings['max_players']==12 and not settings['upnp_enabled'] and not settings['show_in_server_list']
assert stat.S_IMODE(target.stat().st_mode)==0o600 and len(calls)==1 and len(calls[0])==1
identifier=settings['server_identifier'];settings.update(map='/levels/owner/info.json',mods=['owner-mod.zip'],description='owner description',tickrate=45,port=1,upnp_enabled=True)
target.write_text(json.dumps(settings));launch(recipe);settings=json.loads(target.read_bytes())
assert settings['map']=='/levels/owner/info.json' and settings['mods']==['owner-mod.zip'] and settings['description']=='owner description' and settings['tickrate']==45 and settings['server_identifier']==identifier
assert settings['port']==3699 and not settings['upnp_enabled'] and not settings['show_in_server_list']
os.environ['LAN_ONLY']='false';launch(recipe);assert json.loads(target.read_bytes())['show_in_server_list']
for invalid in [b'[]',b'{"port":1,"port":2}',b'{"port":NaN}',b'\xff',b'x'*131073]:
 target.write_bytes(invalid)
 try:launch(recipe)
 except (ValueError,OSError,UnicodeError):pass
 else:raise AssertionError('unsafe owner configuration accepted')
 assert target.read_bytes()==invalid
target.unlink();target.symlink_to(binary)
try:launch(recipe)
except OSError:pass
else:raise AssertionError('linked owner configuration accepted')
assert binary.read_bytes()==b'not executed'
print('KISSMP_PRIVATE_CONFIGURATION_OK')
`
	script = strings.Replace(script, `base = Path("/app/project").resolve(strict=True)`, `base = project.resolve(strict=True)`, 1)
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--entrypoint", "python3", RuntimeImage, "-c", script, string(raw)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "KISSMP_PRIVATE_CONFIGURATION_OK") {
		t.Fatalf("KissMP configuration failed: %v %s", err, out)
	}
}

func TestKissMPCompiledRuntimeBoundary(t *testing.T) {
	recipe, ok := Lookup("tyravex.kissmp.vanilla")
	if !ok || !recipe.Init || recipe.Terminal || recipe.Artifact.Format != "zip" || recipe.LastPort() != 65535 || len(recipe.Args) != 0 {
		t.Fatal("wrong compiled KissMP boundary")
	}
	for _, values := range []map[string]string{{"MAX_PLAYERS": "33"}, {"PORT": "1"}, {"SERVER_NAME": "a\nport 1"}, {"LAN_ONLY": "yes"}} {
		if _, err := recipe.Environment(values); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
	for _, other := range All() {
		if other.ID != "kissmp" && other.ID != "beammp" && other.ID != "cs2d" && other.ID != "gtac" && other.ID != "mindustry" && other.ID != "limbo" && other.ID != "impostor" && other.ID != "nanolimbo" && other.ID != "openmp" && other.ID != "luanti" && other.ID != "sauerbraten" && other.ID != "rimworld-together" && other.ID != "multi-theft-auto" && other.ID != "clone-hero" && other.ID != "powernukkitx" && other.ID != "openra" && other.ID != "openrct2" && other.ID != "mcgalaxy" && other.ID != "neverwinter-nights-ee" && other.ID != "clusterio" && other.ID != "dmp" && other.ID != "assetto-server" && other.ID != "nzp" && other.ID != "soldat" && other.ID != "srb2" && other.ID != "supertuxkart" && other.ID != "teeworlds" && other.ID != "ragecoop" && other.ID != "tachyon" && other.Init {
			t.Fatal("KissMP must not change earlier native runtime options")
		}
	}
}
