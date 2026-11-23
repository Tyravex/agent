package steamcmd

import (
	_ "embed"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const BaseImage = "docker.io/steamcmd/steamcmd@sha256:a42d62fd3bf4f0a70d4d83c16dfd03a080a50ab02dab91cf2e32e6084e14a509"
const RuntimeImage = "tyravex-valheim-runtime:a42d62fd3bf4-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

var worldName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func ValidateEnvironment(values map[string]string) error {
	name, world, password := values["VALHEIM_NAME"], values["VALHEIM_WORLD"], values["VALHEIM_PASSWORD"]
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 64 || !worldName.MatchString(world) || len(password) < 5 || utf8.RuneCountInString(password) > 64 || strings.Contains(name, password) {
		return errors.New("VALHEIM_CONFIGURATION_INVALID")
	}
	for _, value := range []string{name, world, password} {
		if strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("VALHEIM_CONFIGURATION_INVALID")
		}
	}
	return nil
}

const InstallScript = `set -eu
mkdir -p /app/.steamcmd /app/.steam-home /app/project /app/project/saves
cp -R /opt/steamcmd/. /app/.steamcmd/
export HOME=/app/.steam-home
/app/.steamcmd/steamcmd.sh +force_install_dir /app/project +login anonymous +app_update 896660 -beta public validate +quit
test -s /app/project/valheim_server.x86_64
chmod u+x /app/project/valheim_server.x86_64
`

// Fixed shell code expands values inside the container; secrets never enter Docker CLI arguments.
const StartupScript = `export HOME=/app/.steam-home
export SteamAppId=892970
export LD_LIBRARY_PATH=/app/project/linux64:/app/project/valheim_server_Data/Plugins/x86_64
exec /app/project/valheim_server.x86_64 -nographics -batchmode -name "$VALHEIM_NAME" -port 2456 -world "$VALHEIM_WORLD" -password "$VALHEIM_PASSWORD" -savedir /app/project/saves -public 0
`
