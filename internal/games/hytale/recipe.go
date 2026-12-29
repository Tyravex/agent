// Package hytale owns the pinned Java/downloader recipe. OAuth refresh remains in the panel.
package hytale

import (
	_ "embed"
	"errors"
)

const BaseImage = "docker.io/library/eclipse-temurin@sha256:24dd15ea22d69a0e802f9ed1dea120a2778de842c327586c9395e47d57a8f788"
const RuntimeImage = "tyravex-hytale-runtime:24dd15ea22d6-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed extract.py
var Extractor []byte

func ValidateEnvironment(v map[string]string, installing bool) error {
	if v["HYTALE_PATCHLINE"] != "release" && v["HYTALE_PATCHLINE"] != "pre-release" {
		return errors.New("HYTALE_PATCHLINE_INVALID")
	}
	if installing && v["HYTALE_DOWNLOAD_CREDENTIALS"] == "" {
		return errors.New("HYTALE_DOWNLOAD_AUTH_REQUIRED")
	}
	if !installing && (v["HYTALE_SERVER_SESSION_TOKEN"] == "" || v["HYTALE_SERVER_IDENTITY_TOKEN"] == "") {
		return errors.New("HYTALE_SERVER_AUTH_REQUIRED")
	}
	return nil
}

// Credentials stay outside the browsable project. The upstream CLI validates the downloaded payload.
const InstallScript = `set -eu
umask 077
mkdir -p /app/.hytale /app/project
trap 'rm -f /app/.hytale/download-credentials.json' EXIT HUP INT TERM
python3 -c 'import json,os; value=json.loads(os.environ["HYTALE_DOWNLOAD_CREDENTIALS"]); path="/app/.hytale/download-credentials.json"; assert not os.path.islink(path); fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_TRUNC,0o600); f=os.fdopen(fd,"w"); json.dump(value,f); f.close()'
unset HYTALE_DOWNLOAD_CREDENTIALS HYTALE_SERVER_SESSION_TOKEN HYTALE_SERVER_IDENTITY_TOKEN
rm -f /app/.hytale/game.zip
/opt/hytale-downloader -skip-update-check -credentials-path /app/.hytale/download-credentials.json -patchline "$HYTALE_PATCHLINE" -download-path /app/.hytale/game.zip
python3 /opt/tyravex-hytale-extract.py
rm -f /app/.hytale/download-credentials.json /app/.hytale/game.zip
test -s /app/project/Server/HytaleServer.jar
test -s /app/project/Assets.zip
`

// Omit the downloader credentials from the runtime environment entirely.
const StartupScript = `exec java -XX:MaxRAMPercentage=75.0 -jar /app/project/Server/HytaleServer.jar --assets /app/project/Assets.zip --bind 0.0.0.0:5520`
