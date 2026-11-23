package workspacefs

import (
	"errors"
	"io"
	"os"
	"strings"
)

// Generated properties may be edited on either Windows or Linux.
func minecraftProperty(data []byte, key string) string {
	value := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		name, entry, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(name) == key {
			value = strings.TrimSpace(entry)
		}
	}
	return value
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
func minecraftPreflight(root *os.Root) map[string]any {
	blockers := []string{}
	for _, name := range []string{"server.jar", "eula.txt", "server.properties"} {
		if err := check(root, name, false, false); err != nil {
			return map[string]any{"startBlockers": []string{"MINECRAFT_FILES_REQUIRED"}}
		}
		info, err := root.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return map[string]any{"startBlockers": []string{"MINECRAFT_FILES_REQUIRED"}}
		}
	}
	eula, err := smallMinecraftFile(root, "eula.txt")
	if err != nil || minecraftProperty(eula, "eula") != "true" {
		blockers = append(blockers, "MINECRAFT_EULA_REQUIRED")
	}
	properties, err := smallMinecraftFile(root, "server.properties")
	if err != nil || minecraftProperty(properties, "server-port") != "25565" {
		blockers = append(blockers, "MINECRAFT_PORT_INVALID")
	}
	return map[string]any{"startBlockers": blockers}
}
