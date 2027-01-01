package installation

import (
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/transport/protocol"
)

// Eco's measured native .NET startup needs more than 256 threads. Other games keep their existing bound.
func reviewedNativeProcessLimit(args []string, payload protocol.ServiceInstallPayloadV2) []string {
	recipe, ok := steamgames.Lookup(payload.Egg.Key)
	if !ok || recipe.ID != "eco" || recipe.AppID != 739590 || payload.Project.Kind != "steam" || payload.Project.AppID != 739590 {
		return args
	}
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "--pids-limit" {
			args[index+1] = "512"
			return args
		}
	}
	return args
}
