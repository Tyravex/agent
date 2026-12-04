package workspacefs

import (
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"io"
	"os"
)

// Generated properties may be edited on either Windows or Linux.
func minecraftProperty(data []byte, key string) string {
	values, err := mc.Parse(data)
	if err != nil {
		return ""
	}
	return values[key]
}
func smallMinecraftFile(root *os.Root, name string) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, errors.New("MINECRAFT_CONFIG_INVALID")
	}
	data, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(data) > 65536 {
		return nil, errors.New("MINECRAFT_CONFIG_INVALID")
	}
	return data, nil
}
func minecraftPreflight(root *os.Root, managed ...bool) map[string]any {
	blockers := []string{}
	for _, name := range []string{"server.jar", "eula.txt", "server.properties"} {
		allowMissing := name == "server.properties" && len(managed) > 0 && managed[0]
		if err := check(root, name, allowMissing, false); err != nil {
			return map[string]any{"startBlockers": []string{"MINECRAFT_FILES_REQUIRED"}}
		}
		info, err := root.Stat(name)
		if name == "server.properties" && len(managed) > 0 && managed[0] && os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || (info.Size() == 0 && !allowMissing) {
			return map[string]any{"startBlockers": []string{"MINECRAFT_FILES_REQUIRED"}}
		}
	}
	eula, err := smallMinecraftFile(root, "eula.txt")
	if err != nil || minecraftProperty(eula, "eula") != "true" {
		blockers = append(blockers, "MINECRAFT_EULA_REQUIRED")
	}
	properties, err := smallMinecraftFile(root, "server.properties")
	values, parseErr := mc.Parse(properties)
	if os.IsNotExist(err) && len(managed) > 0 && managed[0] {
		// The real start creates a missing properties file with managed network defaults.
	} else if err != nil || parseErr != nil {
		blockers = append(blockers, "MC_CONFIG_INVALID")
	} else if !(len(managed) > 0 && managed[0]) && values["server-port"] != mc.GamePort {
		blockers = append(blockers, "MINECRAFT_PORT_INVALID")
	}
	return map[string]any{"startBlockers": blockers}
}
