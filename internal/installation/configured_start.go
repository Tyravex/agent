package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/games/sevendaystodie"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"strings"
)

// StartConfigured applies staged source files only while the application is stopped.
// The Egg recipe remains fixed; validated port bindings are applied when replacing the stopped container.
func (m *Manager) StartConfigured(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string, files *protocol.ProjectFilesBundle) error {
	if err := protocol.ValidateServiceInstallPayloadV2(payload); err != nil {
		return err
	}
	if err := validateDedicatedGame(payload, values, false); err != nil {
		return err
	}
	if payload.NodeID != m.nodeID {
		return errors.New("wrong node")
	}
	m.mu.Lock()
	state, known := m.states[payload.ServiceID]
	m.mu.Unlock()
	if !known || !state.Ready || state.Configuration == nil {
		return errors.New("installed environment configuration unavailable")
	}
	if state.TransferID != "" {
		return errors.New("SERVICE_TRANSFER_ACTIVE")
	}
	if state.SoftwarePending != "" {
		return errors.New("SOFTWARE_RECOVERY_REQUIRED")
	}
	if state.MinecraftPending != "" {
		return errors.New("MC_RECOVERY_REQUIRED")
	}
	expected, actual := *state.Configuration, payload
	expected.Project, actual.Project = protocol.ServiceGitProject{}, protocol.ServiceGitProject{}
	expected.Variables, actual.Variables = nil, nil
	expected.Network, actual.Network = nil, nil
	if !sameRecipeExceptEggRevision(expected, actual) {
		return errors.New("installed environment configuration changed")
	}
	if state.Configuration.Project.Kind != payload.Project.Kind {
		return errors.New("installed source mode changed")
	}
	previousProject, nextProject := state.Configuration.Project, payload.Project
	if payload.Project.Kind == "minecraft" || payload.Project.Kind == "steam" || payload.Project.Kind == "native-game" || payload.Project.Kind == "hytale" {
		previousProject.HostPort, nextProject.HostPort = 0, 0
		previousProject.HostIP, nextProject.HostIP = "", ""
		previousProject.AdvertisedIP, nextProject.AdvertisedIP = "", ""
	}
	if payload.Project.Kind == "minecraft-proxy" {
		previousProject.Proxy, nextProject.Proxy = nil, nil
		if previousProject.Artifact != nil && nextProject.Artifact != nil && *previousProject.Artifact == *nextProject.Artifact {
			previousProject.Artifact, nextProject.Artifact = nil, nil
		}
	}
	if payload.Project.Kind != "files" && previousProject != nextProject {
		return errors.New("installed Git source changed")
	}
	allowed := map[string]bool{}
	for _, variable := range payload.Variables {
		allowed[variable.Key] = true
		if variable.Required && values[variable.Key] == "" {
			return errors.New("required environment value is missing")
		}
	}
	for key, value := range values {
		if !allowed[key] || strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("invalid environment value")
		}
	}
	if payload.Project.Kind == "files" {
		var err error
		files, err = protocol.ValidateProjectFilesBundle(files, payload.Project)
		if err != nil {
			return err
		}
		if len(files.Files) == 0 && !state.RuntimeEdited {
			return errors.New("PROJECT_FILES_REQUIRED")
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.mu.Lock()
	if _, busy := m.active[payload.ServiceID]; busy {
		m.mu.Unlock()
		return errors.New("service operation already active")
	}
	m.active[payload.ServiceID] = cancel
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.active, payload.ServiceID); m.mu.Unlock() }()
	if err := m.ownedContainer(ctx, payload.ServiceID); err != nil {
		return err
	}
	if err := m.Stop(ctx, payload.ServiceID); err != nil {
		return err
	}
	if err := m.checkDisk(ctx, payload.ServiceID); err != nil {
		return err
	}
	// Mark dependencies unprepared before changing files, including when a later step fails.
	if err := m.updateState(payload.ServiceID, func(s *State) error { s.Prepared = false; return nil }); err != nil {
		return err
	}
	changed := payload.Project.Kind != "minecraft" && payload.Project.Kind != "minecraft-proxy" && payload.Project.Kind != "steam" && payload.Project.Kind != "native-game" && payload.Project.Kind != "hytale" && (!state.Prepared || payload.Project.Kind == "files" && state.AppliedSHA != payload.Project.SHA256)
	if changed {
		if payload.Project.Kind == "files" && state.AppliedSHA != payload.Project.SHA256 {
			// Validate every destination before deleting or copying any managed source file.
			script := `set -eu
mkdir -p /app/project
for entry do
 [ "$entry" = -- ] && continue
 current=/app/project
 [ ! -L "$current" ] || exit 20
 oldIFS=$IFS; IFS=/; set -f
 for part in $entry; do current="$current/$part"; [ ! -L "$current" ] || exit 20; done
 IFS=$oldIFS; set +f
 [ ! -e "$current" ] || [ -f "$current" ] || exit 21
done
for entry do
 [ "$entry" = -- ] && break
 rm -f -- "/app/project/$entry"
done`
			arguments := []string{"-c", script, "sync"}
			for _, entry := range state.UploadedPaths {
				if !protocol.ValidProjectFilePath(entry) {
					return errors.New("invalid stored project path")
				}
				arguments = append(arguments, entry)
			}
			arguments = append(arguments, "--")
			paths := []string{}
			for _, file := range files.Files {
				arguments = append(arguments, file.Path)
				paths = append(paths, file.Path)
			}
			if _, err := m.helper(ctx, payload, "source-check", m.scannerImage, "/bin/sh", arguments...); err != nil {
				return err
			}
			// Keep the new managed-path list even if a subsequent dependency installation fails.
			if err := m.updateState(payload.ServiceID, func(s *State) error { s.UploadedPaths = paths; return nil }); err != nil {
				return err
			}
			if err := m.importProjectFiles(ctx, payload, files); err != nil {
				return err
			}
		}
		if m.WorkspaceEnabled() {
			check := workspacefs.Request{Operation: "runtime.preflight", ProjectDirectory: payload.Project.Subdirectory, StartupMode: payload.Catalog.Startup.Mode, PackageManager: payload.Catalog.Install.PackageManager}
			if payload.Catalog.Startup.Entrypoint != nil {
				check.Entrypoint = *payload.Catalog.Startup.Entrypoint
			}
			result, err := m.workspaceHelper(ctx, payload, payload.JobID+"-preflight", check)
			if err != nil {
				return err
			}
			if !result.OK {
				return errors.New(result.Error)
			}
			if blockers, ok := result.Data["startBlockers"].([]any); !ok || len(blockers) > 0 {
				return errors.New("PROJECT_START_PREFLIGHT_FAILED")
			}
		}
		if _, err := m.helper(ctx, payload, "dependencies", payload.Runtime.Image, "/bin/sh", "-c", dependencyInstallScript(payload.Catalog.Install), "installer"); err != nil {
			return err
		}
	}
	if err := m.checkDisk(ctx, payload.ServiceID); err != nil {
		return err
	}
	if payload.Project.Kind == "minecraft-proxy" {
		result, err := m.workspaceHelper(ctx, payload, payload.JobID+"-proxy-configure", workspacefs.Request{Operation: "proxy.configure", ProxySettings: payload.Project.Proxy})
		if err != nil {
			return err
		}
		if !result.OK {
			return errors.New(result.Error)
		}
	}
	if payload.Project.Kind == "steam" && payload.Project.AppID == 294420 {
		if _, err := m.helperWithInputs(ctx, payload, "game-configure", sevendaystodie.RuntimeImage, "python3", "", values, "-c", sevendaystodie.ConfigureScript); err != nil {
			return err
		}
	}
	// Only replace the verified, stopped container; its persistent volume is retained.
	if _, err := m.command(ctx, "container", "rm", containerName(payload.ServiceID)); err != nil {
		return err
	}
	if err := m.createRuntime(ctx, payload, values, state.Fingerprint); err != nil {
		return err
	}
	if err := m.updateState(payload.ServiceID, func(s *State) error {
		s.Prepared = true
		s.AppliedSHA = payload.Project.SHA256
		s.Configuration = &payload
		return nil
	}); err != nil {
		return err
	}
	if payload.Project.Kind == "hytale" {
		ctx = context.WithValue(ctx, hytaleSessionKey{}, true)
	}
	return m.observeStart(ctx, payload.ServiceID)
}
