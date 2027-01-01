package steamgames

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Worlds remain bounded path components; native query ports are always one below the game allocation.
func validateRisingWorldEnvironment(values map[string]string) error {
	invalid := errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) {
		return invalid
	}
	if p := values["JOIN_PASSWORD"]; p != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(p) {
		return invalid
	}
	if v := values["WORLD_NAME"]; v != "" && (strings.TrimSpace(v) != v || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _-]{0,31}$`).MatchString(v)) {
		return invalid
	}
	if v := values["WORLD_SEED"]; v != "" {
		if _, err := strconv.ParseUint(v, 10, 31); err != nil || !digits.MatchString(v) {
			return invalid
		}
	}
	return nil
}
