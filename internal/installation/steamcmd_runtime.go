package installation

import (
	"context"
	"errors"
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
	"github.com/Tyravex/agent/internal/steamcmd"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func (m *Manager) prepareSteamRuntime(ctx context.Context) error {
	if runtime.GOARCH != "amd64" {
		return errors.New("Valheim requires Linux amd64 containers")
	}
	platform, err := m.command(ctx, "info", "--format", "{{.OSType}}/{{.Architecture}}")
	if err != nil || (strings.TrimSpace(platform) != "linux/x86_64" && strings.TrimSpace(platform) != "linux/amd64") {
		return errors.New("Valheim requires Linux amd64 Docker")
	}
	label, err := m.command(ctx, "image", "inspect", "--format", `{{index .Config.Labels "dev.tyravex.runtime"}}`, steamcmd.RuntimeImage)
	if err == nil && (label == "valheim-v1" || label == "valheim-v1\n") {
		return nil
	}
	directory, err := os.MkdirTemp("", "tyravex-valheim-runtime-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	if err = os.WriteFile(filepath.Join(directory, "Dockerfile"), steamcmd.Dockerfile, 0600); err != nil {
		return err
	}
	_, err = m.command(ctx, "build", "--tag", steamcmd.RuntimeImage, "--file", filepath.Join(directory, "Dockerfile"), directory)
	return err
}

func validateSteamPayload(value protocol.ServiceInstallPayloadV2, values map[string]string) error {
	if value.Project.Kind != "steam" {
		return nil
	}
	return steamcmd.ValidateEnvironment(values)
}

// Installer ownership remains enforced by helper() and the manager's service labels.
func (m *Manager) installSteam(ctx context.Context, payload protocol.ServiceInstallPayloadV2) error {
	if err := m.prepareSteamRuntime(ctx); err != nil {
		return err
	}
	if _, err := m.helper(ctx, payload, "steamcmd", steamcmd.RuntimeImage, "/bin/sh", "-c", steamcmd.InstallScript); err != nil {
		return err
	}
	return nil
}

func steamRuntimeImage(payload protocol.ServiceInstallPayloadV2) string {
	if recipe, ok := nativearchive.Lookup(payload.Egg.Key); ok {
		if recipe.ID == "powernukkitx" {
			return pnxRuntime.Image
		}
		if recipe.ID == "openmp" {
			return openmpRuntime.Image
		}
		if recipe.ID == "openra" {
			return openraRuntime.Image
		}
		if recipe.ID == "mcgalaxy" {
			return mcgalaxyRuntime.Image
		}
		if recipe.ID == "assetto-server" {
			return assettoRuntime.Image
		}
		if recipe.ID == "tachyon" {
			return tachRuntime.Image
		}
		if recipe.ID == "ragecoop" {
			return rageRuntime.Image
		}
		if recipe.ID == "teeworlds" {
			return teeRuntime.Image
		}
		if recipe.ID == "supertuxkart" {
			return stkRuntime.Image
		}
		if recipe.ID == "srb2" {
			return srb2Runtime.Image
		}
		if recipe.ID == "nzp" {
			return nzpRuntime.Image
		}
		if recipe.ID == "dmp" {
			return dmpRuntime.Image
		}
		if recipe.ID == "clusterio" {
			return clusterioRuntime.Image
		}
		if recipe.ID == "openrct2" {
			return openrct2Runtime.Image
		}
		if recipe.DotnetMajor == 10 {
			return dotnet10.Image
		}
		if recipe.JavaMajor == 21 {
			return javaRuntime.Image
		}
		return nativearchive.RuntimeImage
	}
	if recipe, ok := steamgames.Lookup(payload.Egg.Key); ok {
		if recipe.ID == "solace-crafting" && recipe.AppID == 1086950 {
			return solaceRuntime.Image
		}
		if recipe.ID == "svencoop" && recipe.AppID == 276060 {
			return svenRuntime.Image
		}
		if steamgames.UsesReHLDS(recipe, payload.Catalog.ProfileID) {
			return rehldsRuntime.Image
		}
		if recipe.ID == "eco" && recipe.AppID == 739590 {
			return ecoRuntime.Image
		}
		return steamgames.RuntimeImage
	}
	if payload.Project.Kind == "hytale" {
		return "tyravex-hytale-runtime:24dd15ea22d6-v1"
	}
	if payload.Project.Kind == "steam" && payload.Project.AppID == 294420 {
		return "tyravex-sevendaystodie-runtime:a42d62fd3bf4-v1"
	}
	if payload.Project.Kind == "steam" {
		return steamcmd.RuntimeImage
	}
	return payload.Runtime.Image
}
