package workspacefs

import (
	"encoding/json"
	"os"
	"strings"
)

func packageBlockers(root *os.Root, req Request, data []byte) []string {
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return []string{"PROJECT_PACKAGE_INVALID"}
	}
	if req.StartupMode == "npm-start" && strings.TrimSpace(pkg.Scripts["start"]) == "" {
		return []string{"PROJECT_START_SCRIPT_REQUIRED"}
	}
	if req.StartupMode == "node-file" {
		if _, err := root.Stat(req.Entrypoint); err != nil && strings.TrimSpace(pkg.Scripts["build"]) == "" {
			return []string{"PROJECT_ENTRYPOINT_REQUIRED"}
		}
	}
	return []string{}
}
