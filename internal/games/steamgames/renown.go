package steamgames

import (
	"errors"
	"regexp"
	"strings"
)

// Save files share a directory with native account metadata: reject reserved stems.
func validateRenownEnvironment(values map[string]string) error {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	for _, key := range []string{"JOIN_PASSWORD", "ADMIN_PASSWORD"} {
		if values[key] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(values[key]) {
			return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
	}
	save := values["SAVE_NAME"]
	if save != "" {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(save) {
			return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		switch strings.ToLower(save) {
		case "savegamemetadata", "playerfactionsaves", "adminwhitelist", "playertokens":
			return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
	}
	return nil
}
