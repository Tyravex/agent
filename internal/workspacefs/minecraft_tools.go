package workspacefs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func mcHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func mcProperties(root *os.Root) ([]byte, map[string]string, error) {
	if e := check(root, "server.properties", false, false); e != nil {
		return nil, nil, e
	}
	data, e := smallMinecraftFile(root, "server.properties")
	if e != nil {
		return nil, nil, e
	}
	values, e := mc.Parse(data)
	return data, values, e
}
func mcAtomic(root *os.Root, name string, data []byte) error {
	if e := check(root, name, true, false); e != nil {
		return e
	}
	temporary := ".tyravex-mc-" + randomID() + ".tmp"
	file, e := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer root.Remove(temporary)
	_, e = file.Write(data)
	if e == nil {
		e = file.Sync()
	}
	_ = file.Chmod(0644)
	_ = file.Chown(1000, 1000)
	closeErr := file.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temporary, name)
}
func mcPatch(root *os.Root, input mc.Input, changes map[string]string) (map[string]any, error) {
	data, _, e := mcProperties(root)
	if e != nil {
		return nil, e
	}
	if input.Revision == "" || input.Revision != mcHash(data) {
		return nil, ErrConflict
	}
	next, e := mc.Patch(data, changes)
	if e != nil {
		return nil, e
	}
	next, e = mc.NormalizeNetwork(next, nil)
	if e != nil {
		return nil, e
	}
	if e = mcAtomic(root, "server.properties", next); e != nil {
		return nil, e
	}
	return map[string]any{"revision": mcHash(next), "restartRequired": true}, nil
}
func runMinecraftTools(root *os.Root, req Request) (map[string]any, error) {
	if req.ManagedProxy {
		switch req.Operation {
		case "minecraft.extensions.read":
			data, err := minecraftExtensions(root)
			if err == nil {
				data["running"] = req.MinecraftLive
			}
			return data, err
		case "minecraft.extensions.apply":
			if req.MinecraftLive {
				return nil, errors.New("MC_STOP_REQUIRED")
			}
			input := mc.Input{}
			if req.Args.Tool != nil {
				input = *req.Args.Tool
			}
			return applyMinecraftExtensions(root, req, input)
		default:
			return nil, errors.New("MC_UNSUPPORTED_SERVICE")
		}
	}

	input := mc.Input{}
	if req.Args.Tool != nil {
		input = *req.Args.Tool
	}
	_, properties, e := mcProperties(root)
	if e != nil {
		return nil, e
	}
	switch req.Operation {
	case "minecraft.console.read":
		password := properties["rcon.password"]
		ready := properties["enable-rcon"] == "true" && properties["rcon.port"] == mc.RCONPort && len(password) >= 32 && len(password) <= 256
		return map[string]any{"controlsEnabled": ready}, nil
	case "minecraft.console.write":
		if !req.MinecraftLive {
			return nil, errors.New("MC_RUNNING_REQUIRED")
		}
		if properties["enable-rcon"] != "true" {
			return nil, errors.New("MC_CONTROLS_REQUIRED")
		}
		if strings.TrimSpace(input.Command) == "" || len(input.Command) > 1024 || strings.ContainsFunc(input.Command, unicode.IsControl) {
			return nil, errors.New("MC_CONSOLE_INVALID")
		}
		reply, err := mc.RCON(properties["rcon.password"], input.Command)
		if err != nil {
			return nil, err
		}
		return map[string]any{"commandAccepted": true, "reply": reply}, nil
	case "minecraft.extensions.read":
		data, err := minecraftExtensions(root)
		if err == nil {
			data["running"] = req.MinecraftLive
		}
		return data, err
	case "minecraft.extensions.apply":
		if req.MinecraftLive {
			return nil, errors.New("MC_STOP_REQUIRED")
		}
		return applyMinecraftExtensions(root, req, input)
	case "minecraft.status.read":
		result := map[string]any{"state": "stopped", "online": 0, "max": nil, "measuredAt": time.Now().UTC().Format(time.RFC3339)}
		if maximum, err := strconv.Atoi(properties["max-players"]); err == nil && maximum > 0 && maximum <= 100000 {
			result["max"] = maximum
		}
		if !req.MinecraftLive {
			return result, nil
		}
		status, err := mc.Ping()
		if err != nil {
			result["state"] = "unavailable"
			result["online"] = nil
			return result, nil
		}
		status["state"] = "online"
		status["measuredAt"] = result["measuredAt"]
		return status, nil
	case "minecraft.config.read":
		data, values, e := mcProperties(root)
		if e != nil {
			return nil, e
		}
		public := map[string]string{}
		fields := []mc.Field{}
		for _, field := range mc.Fields {
			value, ok := values[field.Key]
			if !ok {
				continue
			}
			if field.Type == "select" && (field.Key == "gamemode" || field.Key == "difficulty") && len(value) == 1 && value[0] >= '0' && value[0] <= '3' {
				field.Options = []string{"0", "1", "2", "3"}
			}
			fields = append(fields, field)
			public[field.Key] = value
		}
		return map[string]any{"revision": mcHash(data), "values": public, "fields": fields, "controlsEnabled": values["enable-rcon"] == "true" && values["rcon.port"] == "25575" && len(values["rcon.password"]) >= 32, "restartRequired": false}, nil
	case "minecraft.config.save":
		if req.MinecraftLive {
			return nil, errors.New("MC_STOP_REQUIRED")
		}
		validated := map[string]string{}
		for key, value := range input.Values {
			validated[key] = value
			if (key == "gamemode" || key == "difficulty") && len(properties[key]) == 1 && properties[key][0] >= '0' && properties[key][0] <= '3' {
				if len(value) != 1 || value[0] < '0' || value[0] > '3' {
					return nil, errors.New("MC_CONFIG_INVALID")
				}
				for _, field := range mc.Fields {
					if field.Key == key {
						validated[key] = field.Options[int(value[0]-'0')]
					}
				}
			}
		}
		if e = mc.ValidateValues(validated); e != nil {
			return nil, e
		}
		for key := range input.Values {
			if _, exists := properties[key]; !exists {
				return nil, errors.New("MC_PROPERTY_UNAVAILABLE")
			}
		}
		return mcPatch(root, input, input.Values)
	case "minecraft.controls.save":
		if req.MinecraftLive {
			return nil, errors.New("MC_STOP_REQUIRED")
		}
		if input.Enabled == nil {
			return nil, errors.New("MC_INVALID_REQUEST")
		}
		changes := map[string]string{"enable-rcon": strconv.FormatBool(*input.Enabled), "rcon.port": "25575", "broadcast-rcon-to-ops": "false"}
		if *input.Enabled && len(properties["rcon.password"]) < 32 {
			var secret [32]byte
			if _, e = rand.Read(secret[:]); e != nil {
				return nil, e
			}
			changes["rcon.password"] = hex.EncodeToString(secret[:])
		}
		return mcPatch(root, input, changes)
	case "minecraft.icon.read":
		if _, e = root.Lstat("server-icon.png"); os.IsNotExist(e) {
			return map[string]any{"contentBase64": "", "revision": mcHash(nil)}, nil
		}
		if e = check(root, "server-icon.png", false, false); e != nil {
			return nil, e
		}
		file, e := root.Open("server-icon.png")
		if e != nil {
			return nil, e
		}
		defer file.Close()
		data, e := readSmallIcon(file)
		if e != nil {
			return nil, e
		}
		return map[string]any{"contentBase64": base64.StdEncoding.EncodeToString(data), "revision": mcHash(data)}, nil
	case "minecraft.icon.save":
		if req.MinecraftLive {
			return nil, errors.New("MC_STOP_REQUIRED")
		}
		return saveMinecraftIcon(root, input)
	case "minecraft.worlds.read":
		return minecraftWorlds(root)
	case "minecraft.world.create", "minecraft.world.clone", "minecraft.world.activate", "minecraft.world.delete", "minecraft.world.import", "minecraft.world.export":
		if req.MinecraftLive {
			return nil, errors.New("MC_STOP_REQUIRED")
		}
		return minecraftWorldAction(root, req, input)
	case "minecraft.players.read":
		return minecraftPlayers(root, properties, req.MinecraftLive)
	case "minecraft.player.action":
		return minecraftPlayerAction(root, properties, input, req.MinecraftLive)
	case "minecraft.diagnostics.read":
		controls := properties["enable-rcon"] == "true" && properties["rcon.port"] == "25575" && len(properties["rcon.password"]) >= 32
		connected := false
		controlsError := ""
		if req.MinecraftLive && controls {
			_, e = mc.RCON(properties["rcon.password"], "list")
			connected = e == nil
			if e != nil {
				controlsError = e.Error()
			}
		}
		level := properties["level-name"]
		if level == "" {
			level = "world"
		}
		return map[string]any{"running": req.MinecraftLive, "controlsEnabled": controls, "controlsConnected": connected, "controlsError": controlsError, "world": level, "portValid": properties["server-port"] == "25565", "eulaAccepted": minecraftProperty([]byte(stringMust(root, "eula.txt")), "eula") == "true", "measuredAt": time.Now().UTC().Format(time.RFC3339)}, nil
	}
	return nil, errors.New("MC_INVALID_REQUEST")
}
func stringMust(root *os.Root, name string) string {
	data, _ := smallMinecraftFile(root, name)
	return string(data)
}
