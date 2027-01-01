package steamgames

import (
	"errors"
	"regexp"
	"strings"
)

// Keep display text and private credentials out of native config syntax and argv injection.
func validateNuclearOptionEnvironment(values map[string]string) error {
	if strings.TrimSpace(values["SERVER_NAME"]) == "" {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	for _, c := range values["SERVER_NAME"] {
		if c < 32 || c == 127 || c == 133 || c == 0x2028 || c == 0x2029 {
			return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
	}
	if values["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(values["JOIN_PASSWORD"]) {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	return nil
}
