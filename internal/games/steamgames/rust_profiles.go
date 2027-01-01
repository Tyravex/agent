package steamgames

import (
	_ "embed"
	"errors"
	"strings"
)

//go:embed configuration/rust_installation.py
var rustInstallationReceipt string

const RustStagingCapability = "service.steamcmd.rust.staging.v1"

// Branches are compiled choices, never shell arguments supplied by an Egg or owner.
func (r Recipe) InstallScriptForProfile(profile *string) (string, error) {
	if !r.ValidProfile(profile) {
		return "", errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	script := r.InstallScript()
	if r.ID != "rust" || r.AppID != 258550 {
		return script, nil
	}
	branch := "public"
	if profile != nil && *profile == "staging" {
		branch = "staging"
	}
	if branch == "staging" {
		script = strings.Replace(script, "+app_update 258550 -beta public validate", "+app_update 258550 -beta staging validate", 1)
	}
	// The marker is outside editable project files and is written only after successful validation.
	script += "\npython3 -c '" + strings.ReplaceAll(rustInstallationReceipt, "'", "'\"'\"'") + "' " + branch + "\n"
	return script, nil
}

// Older agents can run stable Rust; staging requires an explicit advertised contract.
func ProfileCapabilities(r Recipe) []string {
	if r.ID == "rust" && r.AppID == 258550 {
		for _, p := range r.Profiles {
			if p.ID == "staging" {
				return []string{RustStagingCapability}
			}
		}
	}
	return nil
}
