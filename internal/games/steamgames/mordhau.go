package steamgames

import (
	"errors"
	"regexp"
)

// Only compiled scalars enter private INI; no user launch flags or arbitrary map path.
func validateMordhauEnvironment(values map[string]string) error {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	for _, key := range []string{"JOIN_PASSWORD", "ADMIN_PASSWORD"} {
		if values[key] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(values[key]) {
			return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
	}
	return nil
}
