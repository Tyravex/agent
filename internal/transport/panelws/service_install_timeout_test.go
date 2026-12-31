package panelws

import (
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
	"time"
)

func TestInstallationSessionOutlivesReviewedLargeDepots(t *testing.T) {
	p := protocol.ServiceInstallPayloadV2{Egg: protocol.ServiceInstallEgg{Key: "tyravex.rust.vanilla"}}
	if serviceInstallationTimeout(p, false) != 65*time.Minute {
		t.Fatal("Rust installation session ends before the installer")
	}
	if serviceInstallationTimeout(p, true) != 15*time.Minute {
		t.Fatal("starting a service borrowed a long install timeout")
	}
	p.Egg.Key = "tyravex.counterstrike.source"
	if serviceInstallationTimeout(p, false) != 35*time.Minute {
		t.Fatal("reviewed Steam installer truncated")
	}
	p.Egg.Key = "unknown"
	p.Project.Kind = "files"
	if serviceInstallationTimeout(p, false) != 15*time.Minute {
		t.Fatal("unknown payload extended a deadline")
	}
	p.Project.Kind = "hytale"
	if serviceInstallationTimeout(p, false) != 35*time.Minute {
		t.Fatal("Hytale budget regressed")
	}
}
