package steamgames

import (
	"encoding/json"
	"errors"
)

// LaunchConfiguration carries an allowlisted profile as launch metadata, outside user environment values.
// The common launcher can select a profile-specific configuration without losing the owner's other profiles.
func (r Recipe) LaunchConfiguration(profile *string) ([]byte, error) {
	if !r.ValidProfile(profile) {
		return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	selected := ""
	if len(r.Profiles) > 0 {
		selected = r.Profiles[0].ID
	}
	if profile != nil {
		selected = *profile
	}
	return json.Marshal(struct {
		Recipe
		SelectedProfile string `json:"selectedProfile,omitempty"`
	}{r, selected})
}

// Installation selection is shared; each game owns its fixed branch or overlay policy.
func (r Recipe) InstallScriptForProfile(profile *string) (string, error) {
	if !r.ValidProfile(profile) {
		return "", errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "counter-strike-1-6-vanilla" && r.AppID == 90 {
		return r.counterStrikeInstallScript(profile)
	}
	if r.ID == "rust" && r.AppID == 258550 {
		return r.rustInstallScript(profile), nil
	}
	return r.InstallScript(), nil
}

// A profile-specific capability is additional to the long-lived base installer capability.
func ProfileCapabilities(r Recipe) []string {
	if r.ID == "counter-strike-1-6-vanilla" && r.AppID == 90 {
		return r.rehldsProfileCapabilities()
	}
	return r.rustProfileCapabilities()
}
