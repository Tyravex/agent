package nativearchive

import (
	"errors"
	"regexp"
)

// Validate a module stem and native console-sensitive strings before accepting a payload.
func validateNWNEnvironment(values map[string]string) error {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,15}$`).MatchString(values["MODULE_NAME"]) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) {
		return errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	for _, key := range []string{"JOIN_PASSWORD", "DM_PASSWORD"} {
		if values[key] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(values[key]) {
			return errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
		}
	}
	return nil
}
