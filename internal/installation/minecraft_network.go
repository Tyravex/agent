package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func (m *Manager) prepareMinecraftStart(ctx context.Context, payload protocol.ServiceInstallPayloadV2) error {
	result, err := m.workspaceHelper(ctx, payload, payload.JobID+"-managed-network", workspacefs.Request{Operation: "minecraft.network.prepare"})
	if err != nil {
		return err
	}
	if !result.OK {
		return errors.New(result.Error)
	}
	if blockers, ok := result.Data["startBlockers"].([]any); !ok || len(blockers) > 0 {
		return errors.New("MINECRAFT_PREFLIGHT_FAILED")
	}
	return nil
}
