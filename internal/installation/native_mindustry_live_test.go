package installation

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func verifyMindustryApplication(t *testing.T, ctx context.Context, manager *Manager, id string, restarted bool) {
	t.Helper()
	if err := manager.consoleInput(ctx, containerName(id), "version"); err != nil {
		t.Fatal(err)
	}
	if err := manager.consoleInput(ctx, containerName(id), "status"); err != nil {
		t.Fatal(err)
	}
	started, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.StartedAt}}", containerName(id)).Output()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		out, err := exec.CommandContext(ctx, "docker", "logs", "--since", strings.TrimSpace(string(started)), containerName(id)).CombinedOutput()
		text := string(out)
		if err == nil && strings.Contains(text, "Version: Mindustry") {
			if restarted && !strings.Contains(text, "Save loaded.") {
				t.Fatal("restart hosted a new world instead of loading the saved world")
			}
			t.Log("MINDUSTRY_APPLICATION_CONSOLE_AND_WORLD_OK")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Mindustry console did not acknowledge application version")
}
