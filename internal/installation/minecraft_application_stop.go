package installation

import "github.com/Tyravex/agent/internal/transport/protocol"

// Quilt and Folia use a save-and-stop command; automatic Docker restart would race graceful exit.
func usesMinecraftApplicationStop(payload protocol.ServiceInstallPayloadV2) bool {
	return payload.Project.Kind == "minecraft" && payload.Project.SoftwareArtifact != nil && (payload.Project.SoftwareArtifact.Engine == "quilt" || payload.Project.SoftwareArtifact.Engine == "folia")
}
