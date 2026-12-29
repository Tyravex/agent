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
