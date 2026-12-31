package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
)

func TestQuiltStopRequiresOnlyFixedApplicationCommand(t *testing.T) {
	payload := protocol.ServiceInstallPayloadV2{Project: protocol.ServiceGitProject{Kind: "minecraft", SoftwareArtifact: &software.Artifact{Engine: "quilt"}}}
	if !usesMinecraftApplicationStop(payload) {
		t.Fatal("Quilt stop not selected")
	}
	m := &Manager{states: map[string]State{"test": {Configuration: &payload}}, run: func(_ context.Context, args ...string) (string, error) {
		if args[0] == "kill" {
			t.Fatal("graceful stop escalated")
		}
		return "true", nil
	}}
	if err := m.stopDedicatedGame(context.Background(), "test"); err == nil || err.Error() != "CONSOLE_UNAVAILABLE" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.ConfigureConsoleInput(func(_ context.Context, name, input string) error {
		if name != "tyravex-test" || input != "stop" {
			t.Fatal(name, input)
		}
		cancel()
		return nil
	})
	if err := m.stopDedicatedGame(ctx, "test"); err != context.Canceled {
		t.Fatal(err)
	}
}
