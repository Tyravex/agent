package installation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tyravex/agent/internal/games/hytale"
	"github.com/Tyravex/agent/internal/games/sevendaystodie"
	"github.com/Tyravex/agent/internal/transport/protocol"
)

// Only the internal configured-start path can assert that fresh game credentials were delivered.
type hytaleSessionKey struct{}

var gameImageBuild sync.Mutex

func validateDedicatedGame(p protocol.ServiceInstallPayloadV2, values map[string]string, installing bool) error {
	if recipe, ok := nativearchive.Lookup(p.Egg.Key); ok {
		_, err := recipe.Environment(values)
		return err
	}
	if recipe, ok := steamgames.Lookup(p.Egg.Key); ok {
		_, err := recipe.Environment(values)
		return err
	}
	if p.Project.Kind == "hytale" {
		return hytale.ValidateEnvironment(values, installing)
	}
	if p.Project.Kind == "steam" && p.Project.AppID == 294420 {
		return sevendaystodie.ValidateEnvironment(values)
	}
	return validateSteamPayload(p, values)
}

// Docker reads the protected file locally; secret values never appear in CLI arguments.
func gameEnvironmentFile(values map[string]string) (string, error) {
	f, err := os.CreateTemp("", "tyravex-game-env-")
	if err != nil {
		return "", err
	}
	complete := false
	defer func() {
		f.Close()
		if !complete {
			os.Remove(f.Name())
		}
	}()
	if err = f.Chmod(0600); err != nil {
		return "", err
	}
	names := make([]string, 0, len(values))
	for key := range values {
		names = append(names, key)
	}
	sort.Strings(names)
	for _, key := range names {
		if strings.ContainsAny(key+values[key], "\r\n\x00") {
			return "", errors.New("invalid game environment")
		}
		if _, err = fmt.Fprintf(f, "%s=%s\n", key, values[key]); err != nil {
			return "", err
		}
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	complete = true
	return f.Name(), nil
}

func (m *Manager) prepareDedicatedRuntime(ctx context.Context, p protocol.ServiceInstallPayloadV2) error {
	gameImageBuild.Lock()
	defer gameImageBuild.Unlock()
	image, label, dockerfile := sevendaystodie.RuntimeImage, "sevendaystodie-v1", sevendaystodie.Dockerfile
	_, archive := nativearchive.Lookup(p.Egg.Key)
	if _, ok := steamgames.Lookup(p.Egg.Key); ok || archive {
		image, label, dockerfile = steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile
	}
	if p.Project.Kind == "hytale" {
		image, label, dockerfile = hytale.RuntimeImage, "hytale-v1", hytale.Dockerfile
	}
	platform, err := m.command(ctx, "info", "--format", "{{.OSType}}/{{.Architecture}}")
	if err != nil || (strings.TrimSpace(platform) != "linux/amd64" && strings.TrimSpace(platform) != "linux/x86_64") {
		return errors.New("GAME_LINUX_AMD64_REQUIRED")
	}
	installed, err := m.command(ctx, "image", "inspect", "--format", `{{index .Config.Labels "dev.tyravex.runtime"}}`, image)
	if err == nil && strings.TrimSpace(installed) == label {
		return nil
	}
	directory, err := os.MkdirTemp("", "tyravex-game-runtime-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	if err = os.WriteFile(filepath.Join(directory, "Dockerfile"), dockerfile, 0600); err != nil {
		return err
	}
	if p.Project.Kind == "hytale" {
		if err = os.WriteFile(filepath.Join(directory, "extract.py"), hytale.Extractor, 0600); err != nil {
			return err
		}
	}
	_, err = m.command(ctx, "build", "--tag", image, "--file", filepath.Join(directory, "Dockerfile"), directory)
	return err
}

func (m *Manager) installDedicatedGame(ctx context.Context, p protocol.ServiceInstallPayloadV2, values map[string]string) error {
	if err := m.prepareDedicatedRuntime(ctx, p); err != nil {
		return err
	}
	if recipe, ok := nativearchive.Lookup(p.Egg.Key); ok {
		raw, err := json.Marshal(recipe)
		if err != nil {
			return err
		}
		installCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		_, err = m.helperWithInputs(installCtx, p, "native-install", nativearchive.RuntimeImage, "python3", "", nil, "-c", nativearchive.InstallScript, string(raw))
		return err
	}
	image, script := sevendaystodie.RuntimeImage, sevendaystodie.InstallScript
	if recipe, ok := steamgames.Lookup(p.Egg.Key); ok {
		image, script = steamgames.RuntimeImage, recipe.InstallScript()
	}
	if p.Project.Kind == "hytale" {
		image, script = hytale.RuntimeImage, hytale.InstallScript
	}
	values = maps.Clone(values)
	values["TYRAVEX_DISK_MB"] = strconv.FormatInt(p.Resources.DiskMB, 10)
	installCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if _, err := m.helperWithInputs(installCtx, p, "game-install", image, "/bin/sh", "", values, "-c", script); err != nil {
		return err
	}
	if p.Project.Kind == "steam" && p.Project.AppID == 294420 {
		_, err := m.helperWithInputs(ctx, p, "game-configure", image, "python3", "", values, "-c", sevendaystodie.ConfigureScript)
		return err
	}
	return nil
}

func (m *Manager) stopDedicatedGame(ctx context.Context, id string) error {
	m.mu.Lock()
	state := m.states[id]
	m.mu.Unlock()
	if state.Configuration == nil {
		return nil
	}
	p := state.Configuration
	if recipe, ok := nativearchive.Lookup(p.Egg.Key); ok {
		return m.stopNativeGame(ctx, id, recipe.StopSignal, recipe.StopCommand, recipe.StopTimeoutSeconds)
	}
	if recipe, ok := steamgames.Lookup(p.Egg.Key); ok {
		return m.stopNativeSteamGame(ctx, id, recipe)
	}
	seven := p.Project.Kind == "steam" && p.Project.AppID == 294420
	if !seven && p.Project.Kind != "hytale" {
		return nil
	}
	running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
	if err != nil {
		return err
	}
	if strings.TrimSpace(running) != "true" {
		return nil
	}
	if seven {
		_, err = m.command(ctx, "exec", containerName(id), "python3", "-c", sevendaystodie.ConsoleScript, "shutdown")
	} else if m.consoleInput != nil {
		err = m.consoleInput(ctx, containerName(id), "stop")
	} else {
		return errors.New("CONSOLE_UNAVAILABLE")
	}
	if err != nil {
		return err
	}
	// Let the game save its world before Docker is permitted to send a termination signal.
	deadline := time.NewTimer(110 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("GAME_GRACEFUL_STOP_TIMEOUT")
		case <-ticker.C:
			running, err = m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
			if err != nil {
				return err
			}
			if strings.TrimSpace(running) != "true" {
				return nil
			}
		}
	}
}
