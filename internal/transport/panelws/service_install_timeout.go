package panelws

import (
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"time"
)

// The session must outlive the reviewed installer plus setup/reporting overhead.
// Startup keeps its separate short budget; wire payloads cannot choose a deadline.
func serviceInstallationTimeout(payload protocol.ServiceInstallPayloadV2, starting bool) time.Duration {
	if !starting {
		if recipe, ok := steamgames.Lookup(payload.Egg.Key); ok {
			return recipe.InstallTimeout() + 5*time.Minute
		}
	}
	if payload.Project.Kind == "hytale" || payload.Project.Kind == "steam" && payload.Project.AppID == 294420 {
		return 35 * time.Minute
	}
	return 15 * time.Minute
}
