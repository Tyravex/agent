package steamgames

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// Online authentication is explicit; a missing or rejected token never enables offline mode.
func validateEcoEnvironment(values map[string]string) error {
	invalid := errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	for _, key := range []string{"SERVER_NAME", "JOIN_PASSWORD"} {
		for _, c := range values[key] {
			if unicode.IsControl(c) || c == 0x2028 || c == 0x2029 {
				return invalid
			}
		}
	}
	name := values["SERVER_NAME"]
	if name == "" || strings.TrimSpace(name) != name || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(values["WORLD_NAME"]) {
		return invalid
	}
	token := values["SLG_TOKEN"]
	for _, c := range token {
		if c < 33 || c > 126 {
			return invalid
		}
	}
	if values["LAN_ONLY"] == "false" && token == "" || values["LAN_ONLY"] == "true" && values["ADVERTISE_ONLINE"] == "true" {
		return invalid
	}
	return nil
}
