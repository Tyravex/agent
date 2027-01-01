package steamgames

import (
	"errors"
	"regexp"
)

// Branch and native scalar validation are compiled, never remote launch instructions.
func validCompiledInstallBranch(r Recipe) bool {
	return r.InstallBranch == "" || r.ID == "humanitz" && r.AppID == 2728330 && r.InstallBranch == "linuxbranch"
}
func validateHumanitzEnvironment(values map[string]string) error {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(values["SERVER_NAME"]) {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	for _, key := range []string{"JOIN_PASSWORD", "ADMIN_PASSWORD"} {
		if values[key] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(values[key]) {
			return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
	}
	if save := values["SAVE_NAME"]; save != "" && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(save) {
		return errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	return nil
}
