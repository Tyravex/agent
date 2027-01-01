package nativearchive

import (
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestOwnerKeyAndPublicDiscoveryValidation(t *testing.T) {
	r, ok := Lookup("tyravex.assaultcube.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	values, err := r.Environment(nil)
	if err != nil || values["LAN_ONLY"] != "true" {
		t.Fatal(values, err)
	}
	for _, values := range []map[string]string{{"LAN_ONLY": "false"}, {"SERVER_KEY": "invalid"}, {"SERVER_KEY": strings.Repeat("a", 63)}, {"MAX_PLAYERS": "17"}, {"LAN_ONLY": "yes"}, {"UNKNOWN": "value"}, {"SERVER_NAME": "name\n-Ybad"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
	if _, err := r.Environment(map[string]string{"LAN_ONLY": "false", "SERVER_KEY": strings.Repeat("ab", 32)}); err != nil {
		t.Fatal(err)
	}
	if r.LastPort() != 65534 || Capability(r) != "service.native-archive.assaultcube.v1" {
		t.Fatal("wrong port/capability contract")
	}
}

// Linux CI exercises the archive boundary without Docker, networking or game downloads.
func TestArchiveSecurityBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("descriptor-safe extraction uses Linux filesystem flags")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("Python required for native archive security verification")
	}
	command := exec.Command(python, "-B", "-m", "unittest", "install_test", "extraction_zip_test", "extraction_elf_test", "configuration.beammp_test", "beammp_supervisor_test", "cs2d_download_test", "configuration.cs2d_test", "support_artifact_test", "configuration.gtac_test", "mindustry_test", "configuration.limbo_test", "configuration.nanolimbo_test", "configuration.nanolimbo_boundary_test", "configuration.impostor_test", "configuration.rimworld_together_test", "configuration.mta_test", "configuration.clone_hero_test", "configuration.powernukkitx_test", "mta_install_test", "mta_supervisor_test", "runtime.dotnet10.install_test")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("archive boundary failed: %v %s", err, out)
	}
}
func TestOwnerKeyNeverAppearsInArgumentsAndUnsafePathsAreRejected(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker launch tests are opt-in")
	}
	recipe, _ := Lookup("tyravex.assaultcube.vanilla")
	raw, _ := json.Marshal(recipe)
	prefix := strings.Split(LauncherFor(recipe), "if __name__ == ")[0]
	script := prefix + `
import tempfile,stat
root=Path(tempfile.mkdtemp());project=root/'project';(project/'bin_unix').mkdir(parents=True)
(project/'bin_unix/linux_64_server').write_bytes(b'unused')
os.environ.update(TYRAVEX_GAME_HOST_PORT='32170',SERVER_KEY='ab'*32,LAN_ONLY='false',SERVER_NAME='{game} safe')
os.execv=lambda binary,args: print(json.dumps(args))
recipe=json.loads(sys.argv[1])
launch(recipe)
target=root/'.native-assaultcube/params.cfg'
assert target.read_text()=='-Y'+'ab'*32+'\n'
assert stat.S_IMODE(target.stat().st_mode)==0o600
os.environ['SERVER_KEY']=''
os.environ['LAN_ONLY']='true'
launch(recipe);assert target.read_bytes()==b''
target.unlink();target.symlink_to(project/'bin_unix/linux_64_server')
try:launch(recipe)
except OSError:pass
else:raise AssertionError('unsafe private parameter path accepted')
assert (project/'bin_unix/linux_64_server').read_bytes()==b'unused'
print('NATIVE_KEY_BOUNDARY_OK')
`
	script = strings.Replace(script, `base = Path("/app/project").resolve(strict=True)`, `base = project.resolve(strict=True)`, 1)
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--entrypoint", "python3", RuntimeImage, "-c", script, string(raw)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "NATIVE_KEY_BOUNDARY_OK") || strings.Contains(string(out), strings.Repeat("ab", 32)) || !strings.Contains(string(out), "{game} safe") {
		t.Fatalf("unsafe launcher: %v %s", err, out)
	}
}

func TestSelectedLauncherFitsWindowsProcessBoundary(t *testing.T) {
	for _, recipe := range All() {
		source := LauncherFor(recipe)
		if len(source) > 26000 || !strings.Contains(source, "def launch(recipe)") {
			t.Fatal("launcher exceeds reviewed process boundary", recipe.ID, len(source))
		}
		if recipe.ID != "mindustry" && strings.Contains(source, "def supervise_mindustry") {
			t.Fatal("unrelated Java supervisor leaked into another runtime")
		}
	}
}

func TestLauncherSourceNormalizesCheckoutLineEndings(t *testing.T) {
	const unix = "def fixture():\n    return 'original'\n"
	windows := strings.ReplaceAll(unix, "\n", "\r\n")
	if normalizeLauncherSource(windows) != unix || normalizeLauncherSource(unix) != unix {
		t.Fatal("checkout line endings changed the embedded runtime source")
	}
	for _, recipe := range All() {
		if strings.Contains(LauncherFor(recipe), "\r\n") {
			t.Fatal("embedded source retains checkout-dependent line endings", recipe.ID)
		}
	}
}
