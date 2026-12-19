package installation

import (
	"context"
	"fmt"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
)

// BuildTools needs Git and a JDK. Build a dedicated helper image, never install packages on the host.
func (m *Manager) minecraftInstallerImage(ctx context.Context, payload protocol.ServiceInstallPayloadV2) (string, error) {
	artifact := payload.Project.SoftwareArtifact
	if artifact == nil || artifact.Engine != "spigot" {
		return payload.Runtime.Image, nil
	}
	image := fmt.Sprintf("tyravex/spigot-builder:java-%d-v1", payload.Project.JavaMajor)
	if label, err := m.command(ctx, "image", "inspect", "--format", `{{index .Config.Labels "dev.tyravex.runtime"}}`, image); err == nil && (label == "spigot-builder-v1" || label == "spigot-builder-v1\n") {
		return image, nil
	}
	directory, err := os.MkdirTemp("", "tyravex-spigot-builder-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(directory)
	dockerfile := fmt.Sprintf("FROM eclipse-temurin:%d-jdk\nRUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates && rm -rf /var/lib/apt/lists/*\nLABEL dev.tyravex.runtime=spigot-builder-v1\n", payload.Project.JavaMajor)
	if err = os.WriteFile(filepath.Join(directory, "Dockerfile"), []byte(dockerfile), 0600); err != nil {
		return "", err
	}
	_, err = m.command(ctx, "build", "--tag", image, directory)
	return image, err
}
