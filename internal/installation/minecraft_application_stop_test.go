package installation

import (
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
)

func TestMinecraftApplicationStopSelectsOnlyAcceptedRecipes(t *testing.T) {
	for _, row := range []struct {
		kind, engine string
		want         bool
	}{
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
