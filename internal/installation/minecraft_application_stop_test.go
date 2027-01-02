package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
	"testing"
)

func TestMinecraftApplicationStopSelectsOnlyAcceptedRecipes(t *testing.T) {
	for _, row := range []struct {
		kind, engine string
		want         bool
	}{
		{"minecraft", "spigot", true}, {"native-game", "spigot", false},
		{"minecraft", "folia", true}, {"minecraft", "quilt", true},
		{"minecraft", "canvas", true}, {"native-game", "canvas", false},
		{"minecraft", "paper", false}, {"native-game", "folia", false},
	} {
		payload := protocol.ServiceInstallPayloadV2{Project: protocol.ServiceGitProject{Kind: row.kind, SoftwareArtifact: &software.Artifact{Engine: row.engine}}}
		if usesMinecraftApplicationStop(payload) != row.want {
			t.Fatal(row)
		}
	}
	if usesMinecraftApplicationStop(protocol.ServiceInstallPayloadV2{}) {
		t.Fatal("missing artifact accepted")
	}
}

func TestSpigotRestoresOriginalRestartPolicyAfterStopAndFailure(t *testing.T) {
	for _, row := range []struct {
		name, policy, want      string
		cancelStop, failRestore bool
	}{
		{name: "legacy", policy: `{"Name":"unless-stopped","MaximumRetryCount":0}`, want: "unless-stopped"},
		{name: "retry limit", policy: `{"Name":"on-failure","MaximumRetryCount":3}`, want: "on-failure:3"},
		{name: "cancelled", policy: `{"Name":"always","MaximumRetryCount":0}`, want: "always", cancelStop: true},
		{name: "restore failure", policy: `{"Name":"unless-stopped","MaximumRetryCount":0}`, want: "unless-stopped", failRestore: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := []string{}
			running := true
			sent := false
			restored := false
			manager := &Manager{run: func(ctx context.Context, args ...string) (string, error) {
				joined := strings.Join(args, " ")
				calls = append(calls, joined)
				if strings.Contains(joined, "HostConfig.RestartPolicy") {
					return row.policy, nil
				}
				if strings.Contains(joined, "--restart no") {
					return "", nil
				}
				if strings.Contains(joined, "--restart "+row.want) {
					if ctx.Err() != nil {
						t.Fatal("restoration inherited cancellation")
					}
					restored = true
					if row.failRestore {
						return "", errors.New("fixture restoration failure")
					}
					return "", nil
				}
				if strings.Contains(joined, "State.Running") {
					if running {
						return "true", nil
					}
					return "false", nil
				}
				if joined == "container stop --time 60 tyravex-fixture" {
					return "", nil
				}
				t.Fatal("unexpected Docker operation", joined)
				return "", nil
			}}
			manager.ConfigureConsoleInput(func(_ context.Context, name, input string) error {
				if name != "tyravex-fixture" || input != "stop" || len(calls) != 3 {
					t.Fatal(name, input, calls)
				}
				sent = true
				running = false
				if row.cancelStop {
					cancel()
				}
				return nil
			})
			err := manager.stopSpigotApplication(ctx, "fixture")
			if !sent || !restored || (row.cancelStop || row.failRestore) != (err != nil) {
				t.Fatal(err, sent, restored, calls)
			}
			if !strings.HasSuffix(calls[len(calls)-1], "--restart "+row.want+" tyravex-fixture") {
				t.Fatal(calls)
			}
		})
	}
}

func TestSpigotUnknownRestartPolicyDoesNotChangeContainerOrSendInput(t *testing.T) {
	calls := 0
	manager := &Manager{run: func(_ context.Context, args ...string) (string, error) { calls++; return `{"Name":"unknown"}`, nil }}
	manager.ConfigureConsoleInput(func(context.Context, string, string) error { t.Fatal("unknown policy sent stop"); return nil })
	if err := manager.stopSpigotApplication(context.Background(), "fixture"); err == nil || calls != 1 {
		t.Fatal(err, calls)
	}
}
