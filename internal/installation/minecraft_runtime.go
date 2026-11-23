package installation

import (
	"github.com/Tyravex/agent/internal/minecraft"
	"github.com/Tyravex/agent/internal/transport/protocol"
)

func minecraftArtifact(project protocol.ServiceGitProject) minecraft.Artifact {
	return minecraft.Artifact{Version: project.Version, URL: project.URL, SHA1: project.SHA1, Bytes: project.Bytes, JavaMajor: project.JavaMajor}
}

func (m *Manager) stopTimeout(id string) string {
	m.mu.Lock()
	state, ok := m.states[id]
	m.mu.Unlock()
	if ok && state.Configuration != nil && state.Configuration.Project.Kind == "steam" {
		return "120"
	}
	if ok && state.Configuration != nil && state.Configuration.Project.Kind == "minecraft" {
		return "60"
	}
	return "10"
}
