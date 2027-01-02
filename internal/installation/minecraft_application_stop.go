package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strconv"
	"time"
)

// These reviewed engines require application stop and complete world saving before Docker transitions.
func usesMinecraftApplicationStop(payload protocol.ServiceInstallPayloadV2) bool {
	return payload.Project.Kind == "minecraft" && payload.Project.SoftwareArtifact != nil && (payload.Project.SoftwareArtifact.Engine == "spigot" || payload.Project.SoftwareArtifact.Engine == "quilt" || payload.Project.SoftwareArtifact.Engine == "folia" || payload.Project.SoftwareArtifact.Engine == "spongeforge" || payload.Project.SoftwareArtifact.Engine == "spongevanilla" || payload.Project.SoftwareArtifact.Engine == "canvas" || payload.Project.SoftwareArtifact.Engine == "arclight")
}

// Old installations may retain Docker's automatic restart policy. Suspend it
// only for the world-saving stop and restore the exact original policy on
// success or failure. No permanent availability policy is changed here.
func (m *Manager) stopSpigotApplication(ctx context.Context, id string) (failure error) {
	raw, err := m.command(ctx, "container", "inspect", "--format", "{{json .HostConfig.RestartPolicy}}", containerName(id))
	if err != nil {
		return err
	}
	var policy struct {
		Name              string
		MaximumRetryCount int
	}
	if json.Unmarshal([]byte(raw), &policy) != nil {
		return errors.New("MINECRAFT_RESTART_POLICY_UNAVAILABLE")
	}
	if policy.Name == "no" || policy.Name == "" {
		return m.stopNativeGame(ctx, id, "", "stop", 60)
	}
	original := policy.Name
	switch policy.Name {
	case "always", "unless-stopped":
		if policy.MaximumRetryCount != 0 {
			return errors.New("MINECRAFT_RESTART_POLICY_UNAVAILABLE")
		}
	case "on-failure":
		if policy.MaximumRetryCount < 0 {
			return errors.New("MINECRAFT_RESTART_POLICY_UNAVAILABLE")
		}
		if policy.MaximumRetryCount > 0 {
			original += ":" + strconv.Itoa(policy.MaximumRetryCount)
		}
	default:
		return errors.New("MINECRAFT_RESTART_POLICY_UNAVAILABLE")
	}
	if _, err = m.command(ctx, "container", "update", "--restart", "no", containerName(id)); err != nil {
		return err
	}
	defer func() {
		// A cancelled stop must not prevent restoring the operator's policy.
		restore, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, err := m.command(restore, "container", "update", "--restart", original, containerName(id))
		failure = errors.Join(failure, err)
	}()
	if err = m.stopNativeGame(ctx, id, "", "stop", 60); err != nil {
		return err
	}
	// Record the intentional stop before restoring the original restart policy.
	_, err = m.command(ctx, "container", "stop", "--time", "60", containerName(id))
	return err
}
