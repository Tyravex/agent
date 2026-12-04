package tools

// The public allocation is mapped by Docker; Minecraft listens on this fixed
// container port. Never copy a host IP or public port into server.properties.
const GamePort = "25565"
const RCONPort = "25575"

// NormalizeNetwork preserves application settings and canonicalizes network keys,
// including escaped or duplicate keys. Non-nil controls protect the existing
// control configuration during ordinary file replacement and backup restore.
func NormalizeNetwork(data []byte, controls map[string]string) ([]byte, error) {
	changes := map[string]string{
		"server-port":           GamePort,
		"server-ip":             "",
		"enable-query":          "false",
		"query.port":            GamePort,
		"rcon.port":             RCONPort,
		"broadcast-rcon-to-ops": "false",
	}
	if controls != nil {
		changes["enable-rcon"] = "false"
		changes["rcon.password"] = controls["rcon.password"]
		if controls["enable-rcon"] == "true" && len(controls["rcon.password"]) >= 32 {
			changes["enable-rcon"] = "true"
		}
	}
	return Patch(data, changes)
}
