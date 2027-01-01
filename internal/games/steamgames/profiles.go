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
