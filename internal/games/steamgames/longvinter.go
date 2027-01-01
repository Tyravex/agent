package steamgames

import (
	"errors"
	"regexp"
)

// Native INI values never become shell code; only the assigned UDP port enters argv.
func validateLongvinterEnvironment(values map[string]string) error {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) ||
		(values["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9]{12,64}$`).MatchString(values["JOIN_PASSWORD"])) ||
		(values["ADMIN_EOS_ID"] != "" && !regexp.MustCompile(`^[a-fA-F0-9]{32}$`).MatchString(values["ADMIN_EOS_ID"])) {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	return nil
}
