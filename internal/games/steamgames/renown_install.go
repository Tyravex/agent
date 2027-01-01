package steamgames

import "github.com/Tyravex/agent/internal/games/nativeruntime"

// Steam launch metadata is bounded data, not executable flags. Its credentials never enter logs.
func renownMetadataScript() string {
	helper, err := configurationFiles.ReadFile("configuration/renown_vendor.py")
	if err != nil {
		panic(err)
	}
	return `
umask 077
metadata="$(mktemp /app/.steam-home/.renown-metadata.XXXXXX)"
trap 'rm -f "$metadata"' EXIT HUP INT TERM
if ! /app/.steamcmd/steamcmd.sh +login anonymous +app_info_update 1 +app_info_print 1512690 +quit >"$metadata" 2>&1; then
 echo 'RENOWN_VENDOR_METADATA_UNAVAILABLE' >&2
 exit 1
fi
python3 - "$metadata" <<'TYRAVEX_RENOWN_METADATA'
from pathlib import Path
import sys
` + nativeruntime.BoundedFiles + "\n" + string(helper) + `
try:
    setup_renown_vendor(sys.argv[1], Path("/app/project"))
except Exception:
    raise SystemExit("RENOWN_VENDOR_METADATA_INVALID") from None
TYRAVEX_RENOWN_METADATA
rm -f "$metadata"
trap - EXIT HUP INT TERM
`
}
