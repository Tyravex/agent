package installation

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRuntimeUptimeUsesExistingNetworkInspection(t *testing.T) {
	stamp := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339Nano)
	for _, fixture := range []struct {
		name, value    string
		running, known bool
	}{
		{"running", "{}|" + stamp + "|true", true, true},
		{"stopped", "{}|" + stamp + "|false", false, false},
		{"changed during read", "{}|" + stamp + "|false", true, false},
		{"legacy without timestamp", "{}", true, false},
		{"invalid timestamp", "{}|not-a-date|true", true, false},
		{"future timestamp", "{}|" + time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano) + "|true", true, false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			calls := 0
			m, err := NewManager("node-1", "fixture", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
				calls++
				if !strings.Contains(strings.Join(args, " "), ".HostConfig.PortBindings") {
					t.Fatal("unexpected extra Docker call")
				}
				return fixture.value, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			result := m.runtimeMetrics(context.Background(), State{ServiceID: "service-1"}, fixture.running)
			_, known := result["startedAt"]
			if known != fixture.known || calls != 1 {
				t.Fatal("invalid uptime or additional Docker calls", result, calls)
			}
		})
	}
}
