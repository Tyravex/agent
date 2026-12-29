package installation

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Tyravex/agent/internal/transport/protocol"
)

// Only an unchanged, unfinished Minecraft installation may reuse its own empty volume.
// Existing files, unknown ownership and containers using that volume require reconciliation.
func (m *Manager) validateMinecraftRecovery(ctx context.Context, payload protocol.ServiceInstallPayloadV2, previous State, known bool) error {
	dedicated := payload.Project.Kind == "hytale" || payload.Project.Kind == "steam" && payload.Project.AppID == 294420
	if payload.Project.Kind != "minecraft" && !dedicated || !known || previous.Ready || previous.Configuration == nil ||
		previous.NodeID != m.nodeID || previous.ServiceID != payload.ServiceID {
		return protocol.InstallReconciliationRequired
	}
	output, err := m.command(ctx, "volume", "inspect", "--format", "{{json .Labels}}", volumeName(payload.ServiceID))
	var labels map[string]string
	if err != nil || json.Unmarshal([]byte(output), &labels) != nil || labels["dev.tyravex.managed"] != "true" ||
		labels["dev.tyravex.node"] != m.nodeID || labels["dev.tyravex.service"] != payload.ServiceID {
		return protocol.InstallOwnershipMismatch
	}
	containers, err := m.command(ctx, "container", "ls", "--all", "--filter", "volume="+volumeName(payload.ServiceID), "--format", "{{.Names}}")
	if err != nil {
		return protocol.InstallDockerUnavailable
	}
	if strings.TrimSpace(containers) != "" {
		return protocol.InstallReconciliationRequired
	}
	if _, err = m.command(ctx, "image", "pull", m.scannerImage); err != nil {
		return protocol.InstallImageUnavailable
	}
	directory := "/data"
	if dedicated {
		directory = "/data/project"
	}
	args := []string{"container", "run", "--rm", "--pull=never", "--network", "none", "--read-only",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--pids-limit", "32", "--memory", "64m",
		"--mount", "type=volume,source=" + volumeName(payload.ServiceID) + ",target=/data,readonly,volume-nocopy",
		"--entrypoint", "find", m.scannerImage, directory, "-mindepth", "1", "-maxdepth", "1", "-print", "-quit"}
	output, err = m.command(ctx, args...)
	if err != nil {
		return protocol.InstallReconciliationRequired
	}
	if strings.TrimSpace(output) != "" {
		return protocol.InstallVolumeNotEmpty
	}
	return nil
}
