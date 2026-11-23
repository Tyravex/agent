package installation

import (
	"context"
	"strings"
	"testing"
)

func TestKillChecksOwnershipAndPreservesPersistentData(t *testing.T) {
	calls := []string{}
	owned := true
	manager, err := NewManager("node-1", "test-key", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if strings.Contains(line, "{{json .Config.Labels}}") {
			if owned {
				return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
			}
			return `{}`, nil
		}
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Kill(context.Background(), "service-1"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1] != "container stop --time 0 tyravex-service-1" {
		t.Fatal("force stop used an unexpected Docker operation")
	}
	calls = nil
	owned = false
	if err := manager.Kill(context.Background(), "service-1"); err == nil || len(calls) != 1 {
		t.Fatal("foreign container was force stopped")
	}
}
