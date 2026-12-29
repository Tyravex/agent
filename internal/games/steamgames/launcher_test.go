package steamgames

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLauncherDoesNotPrintSecretConfigurationOnParserFailure(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration acceptance is opt-in")
	}
	script := `import pathlib, tempfile, os
os.environ['TYRAVEX_GAME_HOST_PORT']='32170'
p=pathlib.Path(tempfile.mkdtemp())
(p/'server').write_text('unused executable')
(p/'ServerSetting.ini').write_text('[Host]\nprivate-test-parser-secret\n')
` + strings.Replace(LauncherFor(Recipe{Configuration: "craftopia"}), "pathlib.Path('/app/project').resolve(strict=True)", "p", 1)
	script = strings.Replace(script, "pathlib.Path('/app/.machine-id')", "p / 'machine-id'", 1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script, `{"configuration":"craftopia","binary":"server","directory":".","variables":[],"args":[]}`).CombinedOutput()
	if err == nil || !strings.Contains(string(output), "STEAM_GAME_CONFIGURATION_INVALID") || strings.Contains(string(output), "private-test-parser-secret") {
		t.Fatalf("unsafe configuration error output: %v %s", err, output)
	}
}

func TestLauncherSelectsGameSpecificSteamLibraryABI(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker launcher acceptance is opt-in")
	}
	for _, item := range []struct{ key, prefix string }{
		{"tyravex.counterstrike16.vanilla", "/tmp/"},
		{"tyravex.avorion.vanilla", "/app/.steam-home/.steam/sdk64:"},
		{"tyravex.counterstrike.source", "/tmp/"},
	} {
		t.Run(item.key, func(t *testing.T) {
			recipe, ok := Lookup(item.key)
			if !ok {
				t.Fatal("missing recipe")
			}
			script := `import pathlib, tempfile, os
os.environ['TYRAVEX_GAME_HOST_PORT']='32170'
p=pathlib.Path(tempfile.mkdtemp())
(p/'server').write_text('unused executable')
` + strings.Replace(LauncherFor(recipe), "pathlib.Path('/app/project').resolve(strict=True)", "p", 1)
			script = strings.Replace(script, "os.execv(str(binary), [str(binary)] + arguments)", "print(os.environ['LD_LIBRARY_PATH'])", 1)
			// The synthetic executable is never run; use the real argument expansion and library selection.
			input := `{"binary":"server","directory":".","variables":[],"ports":[],"args":[]}`
			if recipe.SteamMod != "" {
				input = `{"steamMod":"cstrike","binary":"server","directory":".","variables":[],"ports":[],"args":[]}`
			}
			if len(recipe.LibraryDirectories) > 0 {
				input = `{"libraryDirectories":["native"],"binary":"server","directory":".","variables":[],"ports":[],"args":[]}`
				script = strings.Replace(script, "print(os.environ['LD_LIBRARY_PATH'])", "assert os.environ['LD_LIBRARY_PATH'].split(':')[0]==str(p/'native');print(os.environ['LD_LIBRARY_PATH'])", 1)
			}

			script = strings.Replace(script, "pathlib.Path('/app/.machine-id')", "p / 'machine-id'", 1)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script, input).CombinedOutput()
			if err != nil || !strings.HasPrefix(strings.TrimSpace(string(output)), item.prefix) {
				t.Fatalf("wrong Steam ABI selection: %v %s", err, output)
			}
		})
	}
}

func TestNativeMachineIdentityIsPersistentAndRefusesUnsafeFiles(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker identity acceptance is opt-in")
	}
	prefix := strings.Split(launchScript, "base = pathlib.Path('/app/project')")[0]
	prefix = strings.Replace(prefix, "pathlib.Path('/app/.machine-id')", "p / 'machine-id'", 1)
	script := `import pathlib,tempfile,os
p=pathlib.Path(tempfile.mkdtemp())
code=` + strconv.Quote(prefix) + `
exec(code)
first=(p/'machine-id').read_bytes()
exec(code)
assert first==(p/'machine-id').read_bytes() and len(first)==33
assert (p/'machine-id').stat().st_mode & 0o777==0o600
(p/'machine-id').unlink()
(p/'other').write_text('must remain unchanged')
(p/'machine-id').symlink_to(p/'other')
try:exec(code)
except OSError:pass
else:raise AssertionError('identity symlink accepted')
assert (p/'other').read_text()=='must remain unchanged'
(p/'machine-id').unlink();os.mkfifo(p/'machine-id')
try:exec(code)
except SystemExit as error:assert str(error)=='STEAM_GAME_IDENTITY_INVALID'
else:raise AssertionError('identity FIFO accepted')
print('IDENTITY_OK')
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script, "{}").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "IDENTITY_OK") {
		t.Fatalf("unsafe machine identity: %v %s", err, output)
	}
}
