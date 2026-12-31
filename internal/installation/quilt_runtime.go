package installation

import "github.com/Tyravex/agent/internal/transport/protocol"

// Quilt uses a save-and-stop command; an automatic Docker restart would race its graceful exit.
func isQuiltProject(payload protocol.ServiceInstallPayloadV2) bool {
	return payload.Project.Kind == "minecraft" && payload.Project.SoftwareArtifact != nil && payload.Project.SoftwareArtifact.Engine == "quilt"
}
