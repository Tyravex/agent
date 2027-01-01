package steamgames

import (
	"errors"
	"regexp"
	"strconv"
)

// World identifiers and seeds remain JSON numbers, never arbitrary launch or file paths.
func validatePlainsOfPainEnvironment(values map[string]string) error {
	invalid := errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) {
		return invalid
	}
	if password := values["JOIN_PASSWORD"]; password != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(password) {
		return invalid
	}
	for _, key := range []string{"WORLD_ID", "WORLD_SEED"} {
		value := values[key]
		if value == "" {
			continue
		}
		n, err := strconv.ParseUint(value, 10, 31)
		if !digits.MatchString(value) || err != nil || key == "WORLD_ID" && n == 0 {
			return invalid
		}
	}
	return nil
}
