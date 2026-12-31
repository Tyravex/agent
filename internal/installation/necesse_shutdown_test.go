package installation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNecesseShutdownRequiresCurrentWorldSave(t *testing.T) {
	for _, tc := range []struct {
		name, logs                                              string
		code                                                    int
		running, oom, badInspect, badLogs, missingStart, accept bool
	}{
		{name: "saved", logs: "Completed world save before stopping server\nStopped server with code: SERVER_STOPPED", accept: true},
		{name: "no save", logs: "with code: SERVER_STOPPED"}, {name: "no stop", logs: "Completed world save before stopping server"},
		{name: "crash", logs: "Completed world save before stopping server\nwith code: SERVER_STOPPED\nCrash outside ticking"},
		{name: "oom", oom: true}, {name: "running", running: true}, {name: "signal", code: 130}, {name: "inspect", badInspect: true}, {name: "logs", badLogs: true}, {name: "no start", missingStart: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Manager{run: func(_ context.Context, args ...string) (string, error) {
				if args[0] == "logs" {
					if strings.Join(args, " ") != "logs --since 2026-12-31T12:00:00Z --tail 200 tyravex-necesse-test" {
						t.Fatal(args)
					}
					if tc.badLogs {
						return "", errors.New("offline")
					}
					return tc.logs, nil
				}
				if tc.badInspect {
					return "{", nil
				}
				started := "2026-12-31T12:00:00Z"
				if tc.missingStart {
					started = ""
				}
				raw, _ := json.Marshal(map[string]any{"Running": tc.running, "OOMKilled": tc.oom, "ExitCode": tc.code, "StartedAt": started})
				return string(raw), nil
			}}
			if err := m.verifyNecesseShutdown(context.Background(), "necesse-test"); (err == nil) != tc.accept {
				t.Fatal(err)
			}
		})
	}
}
