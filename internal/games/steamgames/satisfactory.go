package steamgames

import (
	"errors"
	"regexp"
	"strings"
)

// First-boot ownership is initialized on loopback; reject unsafe native fields before any child starts.
func validateSatisfactoryEnvironment(values map[string]string) error {
	invalid := errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	name := values["SERVER_NAME"]
	if strings.TrimSpace(name) != name || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(name) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(values["WORLD_NAME"]) {
		return invalid
	}
	for _, key := range []string{"ADMIN_PASSWORD", "JOIN_PASSWORD"} {
		value := values[key]
		if key == "JOIN_PASSWORD" && value == "" {
			continue
		}
		if !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(value) {
			return invalid
		}
	}
	if values["JOIN_PASSWORD"] == values["ADMIN_PASSWORD"] {
		return invalid
	}
	return nil
}
