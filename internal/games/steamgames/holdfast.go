package steamgames

import (
	"errors"
	"regexp"
	"strings"
)

// Text configuration has one value per line; reject ambiguous names and credential delimiters before launch.
func validateHoldfastEnvironment(values map[string]string) error {
	invalid := errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	name := values["SERVER_NAME"]
	if strings.TrimSpace(name) != name || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(name) {
		return invalid
	}
	for _, key := range []string{"JOIN_PASSWORD", "ADMIN_PASSWORD"} {
		if value := values[key]; value != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(value) {
			return invalid
		}
	}
	return nil
}
