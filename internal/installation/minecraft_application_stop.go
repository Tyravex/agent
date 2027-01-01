package installation

import "github.com/Tyravex/agent/internal/transport/protocol"

// Region-threaded servers and Quilt require application stop before Docker lifecycle transitions.
func usesMinecraftApplicationStop(payload protocol.ServiceInstallPayloadV2) bool {
	return payload.Project.Kind == "minecraft" && payload.Project.SoftwareArtifact != nil && (payload.Project.SoftwareArtifact.Engine == "quilt" || payload.Project.SoftwareArtifact.Engine == "folia" || payload.Project.SoftwareArtifact.Engine == "canvas" || payload.Project.SoftwareArtifact.Engine == "arclight")
}
