package steamgames

import (
	"context"
	"os"
	"os/exec"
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
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script, input).CombinedOutput()
			if err != nil || !strings.HasPrefix(strings.TrimSpace(string(output)), item.prefix) {
				t.Fatalf("wrong Steam ABI selection: %v %s", err, output)
			}
		})
	}
}
