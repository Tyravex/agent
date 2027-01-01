package steamgames

import (
	"errors"
	rehldsRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/rehlds"
	"strings"
)

const ReHLDSCapability = "service.steamcmd.counter-strike-1-6.rehlds.v1"

// ReHLDS is a separate installation contract: never downgrade an existing Vanilla directory implicitly.
func UsesReHLDS(r Recipe, profile *string) bool {
	return r.ID == "counter-strike-1-6-vanilla" && r.AppID == 90 && r.SteamMod == "cstrike" && profile != nil && *profile == "rehlds" && r.ValidProfile(profile)
}
func rehldsInstallScript(r Recipe, profile *string) (string, error) {
	if !UsesReHLDS(r, profile) {
		return "", errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	return "python3 -B -c '" + strings.ReplaceAll(rehldsRuntime.Installer, "'", "'\"'\"'") + "'\n", nil
}

func (r Recipe) counterStrikeInstallScript(profile *string) (string, error) {
	if UsesReHLDS(r, profile) {
		return rehldsInstallScript(r, profile)
	}
	// Reject reverse conversion before SteamCMD can alter any existing project files.
	return "if [ -e /app/.tyravex-rehlds-install.json ] || [ -L /app/.tyravex-rehlds-install.json ]; then echo STEAM_GAME_PROFILE_REINSTALL_REQUIRED >&2; exit 1; fi\n" + r.InstallScript(), nil
}
func (r Recipe) rehldsProfileCapabilities() []string {
	for _, profile := range r.Profiles {
		if UsesReHLDS(r, &profile.ID) {
			return []string{ReHLDSCapability}
		}
	}
	return nil
}
