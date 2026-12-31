package installation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// An observed 137 alone must never turn an interrupted or OOM-killed game into a successful stop.
func TestRustShutdownRequiresCurrentSavedQuitWithoutOOM(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		code                        int
		running, oom                bool
		log                         string
		badInspect, badLogs, accept bool
	}{
		{name: "saved clean exit", code: 0, log: "Saving complete\nServer Shutting Down (quit)\nTYRAVEX_RUST_EXIT code=0 oomKillDelta=0", accept: true},
		{name: "saved vendor child exit", code: 137, log: "Saving complete\nServer Shutting Down (quit)\nTYRAVEX_RUST_EXIT code=137 oomKillDelta=0", accept: true},
		{name: "arbitrary kill", code: 137, log: "Saving complete"},
		{name: "OOM", code: 137, oom: true, log: "Saving complete\nServer Shutting Down (quit)\nTYRAVEX_RUST_EXIT code=137 oomKillDelta=0"},
		{name: "cgroup OOM receipt", code: 137, log: "Saving complete\nServer Shutting Down (quit)\nTYRAVEX_RUST_EXIT code=137 oomKillDelta=1"},
		{name: "still running", running: true}, {name: "other exit", code: 1},
		{name: "no save", log: "Server Shutting Down (quit)\nTYRAVEX_RUST_EXIT code=0 oomKillDelta=0"},
		{name: "no quit", log: "Saving complete\nTYRAVEX_RUST_EXIT code=0 oomKillDelta=0"},
		{name: "unavailable inspect", badInspect: true}, {name: "unavailable logs", badLogs: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Manager{run: func(_ context.Context, args ...string) (string, error) {
				if args[0] == "logs" {
					if strings.Join(args, " ") != "logs --since 2026-12-31T10:00:00Z --tail 200 tyravex-rust-test" {
						t.Fatal("logs were not bounded to the current start", args)
					}
					if tc.badLogs {
						return "", errors.New("offline")
					}
					return tc.log, nil
				}
				if tc.badInspect {
					return "{", nil
				}
				raw, _ := json.Marshal(map[string]any{"Running": tc.running, "OOMKilled": tc.oom, "ExitCode": tc.code, "StartedAt": "2026-12-31T10:00:00Z"})
				return string(raw), nil
			}}
			err := m.verifyRustShutdown(context.Background(), "rust-test")
			if tc.accept != (err == nil) {
				t.Fatalf("unexpected shutdown decision: %v", err)
			}
		})
	}
}
