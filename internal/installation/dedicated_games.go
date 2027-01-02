package installation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	javaRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime"
	assettoRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/assetto"
	clusterioRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/clusterio"
	dmpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/dmp"
	"github.com/Tyravex/agent/internal/games/nativearchive/runtime/dotnet10"
	mcgalaxyRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/mcgalaxy"
	nzpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/nzp"
	openmpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/openmp"
	openraRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/openra"
	openrct2Runtime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/openrct2"
	pnxRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/powernukkitx"
	rageRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/ragecoop"
	srb2Runtime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/srb2"
	stkRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/supertuxkart"
	tachRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/tachyon"
	teeRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/teeworlds"
	"github.com/Tyravex/agent/internal/games/steamgames"
	ecoRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/eco"
	rehldsRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/rehlds"
	solaceRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/solace"
	svenRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/svencoop"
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
	recipe, archive := nativearchive.Lookup(p.Egg.Key)
	if _, ok := steamgames.Lookup(p.Egg.Key); ok || archive {
		image, label, dockerfile = steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile
	}

	if steam, ok := steamgames.Lookup(p.Egg.Key); ok && steam.ID == "eco" && steam.AppID == 739590 {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = ecoRuntime.Image, ecoRuntime.Label, ecoRuntime.Dockerfile
	}
	if steam, ok := steamgames.Lookup(p.Egg.Key); ok && steam.ID == "solace-crafting" && steam.AppID == 1086950 {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = solaceRuntime.Image, solaceRuntime.Label, solaceRuntime.Dockerfile
	}
	if steam, ok := steamgames.Lookup(p.Egg.Key); ok && steam.ID == "svencoop" && steam.AppID == 276060 {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = svenRuntime.Image, svenRuntime.Label, svenRuntime.Dockerfile
	}
	if p.Project.Kind == "hytale" {
		image, label, dockerfile = hytale.RuntimeImage, "hytale-v1", hytale.Dockerfile
	}
	if steam, ok := steamgames.Lookup(p.Egg.Key); ok && steamgames.UsesReHLDS(steam, p.Catalog.ProfileID) {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = rehldsRuntime.Image, rehldsRuntime.Label, rehldsRuntime.Dockerfile
	}
	if archive && recipe.JavaMajor == 21 {
		// The Java layer depends on the reviewed native base, not on another game's identity.
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = javaRuntime.Image, javaRuntime.Label, javaRuntime.Dockerfile
	}
	if archive && recipe.ID == "powernukkitx" {
		if err := m.prepareReviewedGameImage(ctx, p, javaRuntime.Image, javaRuntime.Label, javaRuntime.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = pnxRuntime.Image, pnxRuntime.Label, pnxRuntime.Dockerfile
	}
	if archive && recipe.DotnetMajor == 10 {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = dotnet10.Image, dotnet10.Label, dotnet10.Dockerfile
	}
	if archive && (recipe.ID == "openra" || recipe.ID == "mcgalaxy" || recipe.ID == "dmp" || recipe.ID == "ragecoop") {
		if err := m.prepareReviewedGameImage(ctx, p, dotnet10.Image, dotnet10.Label, dotnet10.Dockerfile); err != nil {
			return err
		}
	}
	if archive && recipe.ID == "openra" {
		image, label, dockerfile = openraRuntime.Image, openraRuntime.Label, openraRuntime.Dockerfile
	}
	if archive && recipe.ID == "mcgalaxy" {
		image, label, dockerfile = mcgalaxyRuntime.Image, mcgalaxyRuntime.Label, mcgalaxyRuntime.Dockerfile
	}
	if archive && recipe.ID == "dmp" {
		image, label, dockerfile = dmpRuntime.Image, dmpRuntime.Label, dmpRuntime.Dockerfile
	}
	if archive && recipe.ID == "assetto-server" {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = assettoRuntime.Image, assettoRuntime.Label, assettoRuntime.Dockerfile
	}
	if archive && recipe.ID == "tachyon" {
		image, label, dockerfile = tachRuntime.Image, tachRuntime.Label, tachRuntime.Dockerfile
	}
	if archive && recipe.ID == "ragecoop" {
		image, label, dockerfile = rageRuntime.Image, rageRuntime.Label, rageRuntime.Dockerfile
	}
	if archive && recipe.ID == "teeworlds" {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = teeRuntime.Image, teeRuntime.Label, teeRuntime.Dockerfile
	}
	if archive && recipe.ID == "supertuxkart" {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = stkRuntime.Image, stkRuntime.Label, stkRuntime.Dockerfile
	}
	if archive && recipe.ID == "srb2" {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = srb2Runtime.Image, srb2Runtime.Label, srb2Runtime.Dockerfile
	}
	if archive && recipe.ID == "nzp" {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = nzpRuntime.Image, nzpRuntime.Label, nzpRuntime.Dockerfile
	}
	if archive && recipe.ID == "clusterio" {
		image, label, dockerfile = clusterioRuntime.Image, clusterioRuntime.Label, clusterioRuntime.Dockerfile
	}
	if archive && recipe.ID == "openrct2" {
		image, label, dockerfile = openrct2Runtime.Image, openrct2Runtime.Label, openrct2Runtime.Dockerfile
	}
	if archive && recipe.ID == "openmp" {
		if err := m.prepareReviewedGameImage(ctx, p, steamgames.RuntimeImage, "native-steam-v6", steamgames.Dockerfile); err != nil {
			return err
		}
		image, label, dockerfile = openmpRuntime.Image, openmpRuntime.Label, openmpRuntime.Dockerfile
	}
	return m.prepareReviewedGameImage(ctx, p, image, label, dockerfile)
}

// The caller serializes image creation. Every image and Dockerfile comes from compiled sources.
func (m *Manager) prepareReviewedGameImage(ctx context.Context, p protocol.ServiceInstallPayloadV2, image, label string, dockerfile []byte) error {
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
	if label == solaceRuntime.Label {
		if err := solaceRuntime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == svenRuntime.Label {
		entries, e := svenRuntime.BuildFiles.ReadDir(".")
		if e != nil {
			return e
		}
		for _, entry := range entries {
			data, e := svenRuntime.BuildFiles.ReadFile(entry.Name())
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(directory, entry.Name()), data, 0600); e != nil {
				return e
			}
		}
	}
	if label == rehldsRuntime.Label {
		entries, e := rehldsRuntime.BuildFiles.ReadDir(".")
		if e != nil {
			return e
		}
		for _, entry := range entries {
			data, e := rehldsRuntime.BuildFiles.ReadFile(entry.Name())
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(directory, entry.Name()), data, 0600); e != nil {
				return e
			}
		}
	}
	if label == assettoRuntime.Label {
		entries, e := assettoRuntime.BuildFiles.ReadDir(".")
		if e != nil {
			return e
		}
		for _, entry := range entries {
			data, e := assettoRuntime.BuildFiles.ReadFile(entry.Name())
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(directory, entry.Name()), data, 0600); e != nil {
				return e
			}
		}
	}
	if label == tachRuntime.Label {
		if err := tachRuntime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == rageRuntime.Label {
		if err := rageRuntime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == teeRuntime.Label {
		if err := teeRuntime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == stkRuntime.Label {
		if err := stkRuntime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == srb2Runtime.Label {
		if err := srb2Runtime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == nzpRuntime.Label {
		if err := nzpRuntime.WriteBuildContext(directory); err != nil {
			return err
		}
	}
	if label == dmpRuntime.Label {
		entries, e := dmpRuntime.BuildFiles.ReadDir(".")
		if e != nil {
			return e
		}
		for _, entry := range entries {
			data, e := dmpRuntime.BuildFiles.ReadFile(entry.Name())
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(directory, entry.Name()), data, 0600); e != nil {
				return e
			}
		}
	}
	if label == clusterioRuntime.Label {
		entries, e := clusterioRuntime.BuildFiles.ReadDir(".")
		if e != nil {
			return e
		}
		for _, entry := range entries {
			data, e := clusterioRuntime.BuildFiles.ReadFile(entry.Name())
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(directory, entry.Name()), data, 0600); e != nil {
				return e
			}
		}
	}
	if label == openraRuntime.Label {
		if err = os.WriteFile(filepath.Join(directory, "source.py"), openraRuntime.SourceBuilder, 0600); err != nil {
			return err
		}
	}
	if label == openrct2Runtime.Label {
		if err = os.WriteFile(filepath.Join(directory, "source.py"), openrct2Runtime.SourceBuilder, 0600); err != nil {
			return err
		}
	}
	if label == mcgalaxyRuntime.Label {
		if err = os.WriteFile(filepath.Join(directory, "source.py"), mcgalaxyRuntime.SourceBuilder, 0600); err != nil {
			return err
		}
	}
	if label == dotnet10.Label {
		if err = os.WriteFile(filepath.Join(directory, "install.py"), dotnet10.Installer, 0600); err != nil {
			return err
		}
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
		image, script := nativearchive.RuntimeImage, nativearchive.InstallScript
		if recipe.ID == "assetto-server" {
			image, script = assettoRuntime.Image, assettoRuntime.Installer
		}
		if recipe.ID == "tachyon" {
			image, script = tachRuntime.Image, tachRuntime.Installer
		}
		if recipe.ID == "ragecoop" {
			image, script = rageRuntime.Image, rageRuntime.Installer
		}
		if recipe.ID == "teeworlds" {
			image, script = teeRuntime.Image, teeRuntime.Installer
		}
		if recipe.ID == "supertuxkart" {
			image, script = stkRuntime.Image, stkRuntime.Installer
		}
		if recipe.ID == "srb2" {
			image, script = srb2Runtime.Image, srb2Runtime.Installer
		}
		if recipe.ID == "nzp" {
			image, script = nzpRuntime.Image, nzpRuntime.Installer
		}
		if recipe.ID == "dmp" {
			image, script = dmpRuntime.Image, dmpRuntime.Installer
		}
		if recipe.ID == "clusterio" {
			image, script = clusterioRuntime.Image, clusterioRuntime.Installer
		}
		if recipe.ID == "openra" {
			image, script = openraRuntime.Image, openraRuntime.Installer
		}
		if recipe.ID == "openrct2" {
			image, script = openrct2Runtime.Image, openrct2Runtime.Installer
		}
		if recipe.ID == "mcgalaxy" {
			image, script = mcgalaxyRuntime.Image, mcgalaxyRuntime.Installer
		}
		_, err = m.helperWithInputs(installCtx, p, "native-install", image, "python3", "", nil, "-c", script, string(raw))
		return err
	}
	image, script := sevendaystodie.RuntimeImage, sevendaystodie.InstallScript
	if recipe, ok := steamgames.Lookup(p.Egg.Key); ok {
		var err error
		script, err = recipe.InstallScriptForProfile(p.Catalog.ProfileID)
		if err != nil {
			return err
		}
		image = steamgames.RuntimeImage
		if recipe.ID == "solace-crafting" && recipe.AppID == 1086950 {
			image = solaceRuntime.Image
		}
		if recipe.ID == "svencoop" && recipe.AppID == 276060 {
			image = svenRuntime.Image
		}
		if steamgames.UsesReHLDS(recipe, p.Catalog.ProfileID) {
			image = rehldsRuntime.Image
		}
	}
	if p.Project.Kind == "hytale" {
		image, script = hytale.RuntimeImage, hytale.InstallScript
	}
	values = maps.Clone(values)
	values["TYRAVEX_DISK_MB"] = strconv.FormatInt(p.Resources.DiskMB, 10)
	timeout := 30 * time.Minute
	if recipe, ok := steamgames.Lookup(p.Egg.Key); ok {
		timeout = recipe.InstallTimeout()
	}
	installCtx, cancel := context.WithTimeout(ctx, timeout)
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
	if usesMinecraftApplicationStop(*p) {
		if p.Project.SoftwareArtifact.Engine == "spigot" {
			return m.stopSpigotApplication(ctx, id)
		}
		return m.stopNativeGame(ctx, id, "", "stop", 60)
	}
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

// Transfer targets must build derived game images locally; these tags are not registry artifacts.
func (m *Manager) prepareTransferRuntime(ctx context.Context, payload protocol.ServiceInstallPayloadV2) error {
	_, managedSteam := steamgames.Lookup(payload.Egg.Key)
	if payload.Project.Kind == "native-game" || payload.Project.Kind == "hytale" || managedSteam || payload.Project.Kind == "steam" && payload.Project.AppID == 294420 {
		return m.prepareDedicatedRuntime(ctx, payload)
	}
	if payload.Project.Kind == "steam" {
		return m.prepareSteamRuntime(ctx)
	}
	_, err := m.command(ctx, "image", "pull", steamRuntimeImage(payload))
	return err
}
