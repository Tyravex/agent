package installation

import (
	"github.com/Tyravex/agent/internal/transport/protocol"
	"reflect"
	"testing"
)

func TestEcoProcessLimitRemainsCompiledAndSpecific(t *testing.T) {
	for _, test := range []struct {
		key, kind string
		app       int
		want      string
	}{{"tyravex.eco.vanilla", "steam", 739590, "512"}, {"tyravex.eco.vanilla", "steam", 1, "256"}, {"tyravex.eco.vanilla", "git", 739590, "256"}, {"tyravex.satisfactory.vanilla", "steam", 1690800, "256"}, {"unknown", "steam", 739590, "256"}} {
		payload := protocol.ServiceInstallPayloadV2{}
		payload.Egg.Key = test.key
		payload.Project.Kind = test.kind
		payload.Project.AppID = test.app
		before := []string{"--memory", "8192m", "--pids-limit", "256", "--cap-drop", "ALL"}
		after := reviewedNativeProcessLimit(before, payload)
		want := []string{"--memory", "8192m", "--pids-limit", test.want, "--cap-drop", "ALL"}
		if !reflect.DeepEqual(after, want) {
			t.Fatalf("unexpected limit for %s/%s", test.key, test.kind)
		}
	}
}
