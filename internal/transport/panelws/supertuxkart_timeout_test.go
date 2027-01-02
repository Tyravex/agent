package panelws

import (
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
	"time"
)

func TestSuperTuxKartFirstImageBuildHasCompiledBudget(t *testing.T) {
	payload := protocol.ServiceInstallPayloadV2{Egg: protocol.ServiceInstallEgg{Key: "tyravex.supertuxkart.server"}}
	if serviceInstallationTimeout(payload, false) != 50*time.Minute {
		t.Fatal("source build session is truncated")
	}
	if serviceInstallationTimeout(payload, true) != 15*time.Minute {
		t.Fatal("starting borrowed an installation budget")
	}
	payload.Egg.Key = "tyravex.srb2.server"
	if serviceInstallationTimeout(payload, false) != 15*time.Minute {
		t.Fatal("existing native budget changed")
	}
}
