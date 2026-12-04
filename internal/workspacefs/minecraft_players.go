package workspacefs

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

var minecraftPlayerName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
var minecraftUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func mcJSONList(root *os.Root, name string) ([]map[string]any, []byte, error) {
	if _, e := root.Lstat(name); os.IsNotExist(e) {
		return []map[string]any{}, nil, nil
	}
	if e := check(root, name, false, false); e != nil {
		return nil, nil, e
	}
	file, e := root.Open(name)
	if e != nil {
		return nil, nil, e
	}
	defer file.Close()
	data, e := io.ReadAll(io.LimitReader(file, 4194305))
	if e != nil || len(data) > 4194304 {
		return nil, nil, errors.New("MC_PLAYER_DATA_INVALID")
	}
	var entries []map[string]any
	if json.Unmarshal(data, &entries) != nil || len(entries) > 20000 {
		return nil, nil, errors.New("MC_PLAYER_DATA_INVALID")
	}
	return entries, data, nil
}
func minecraftPlayers(root *os.Root, props map[string]string, live bool) (map[string]any, error) {
	players := map[string]map[string]any{}
	revisionData := []byte{}
	for _, file := range []struct{ name, flag string }{{"usercache.json", ""}, {"whitelist.json", "whitelisted"}, {"banned-players.json", "banned"}, {"ops.json", "operator"}} {
		entries, data, e := mcJSONList(root, file.name)
		if e != nil {
			return nil, e
		}
		revisionData = append(revisionData, []byte(file.name)...)
		revisionData = append(revisionData, data...)
		for _, entry := range entries {
			name, _ := entry["name"].(string)
			if !minecraftPlayerName.MatchString(name) {
				continue
			}
			key := strings.ToLower(name)
			if players[key] == nil {
				uuid, _ := entry["uuid"].(string)
				players[key] = map[string]any{"name": name, "uuid": uuid, "online": nil, "whitelisted": false, "banned": false, "operator": false}
			}
			if file.flag != "" {
				players[key][file.flag] = true
			}
		}
	}
	connected := false
	if live && props["enable-rcon"] == "true" {
		reply, e := mc.RCON(props["rcon.password"], "list")
		status, pingErr := mc.Ping()
		if e == nil && pingErr == nil {
			_, names, ok := strings.Cut(reply, ":")
			online := []string{}
			valid := ok
			for _, name := range strings.Split(strings.TrimSpace(names), ",") {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				if !minecraftPlayerName.MatchString(name) {
					valid = false
					break
				}
				online = append(online, name)
			}
			if valid && len(online) == status["online"].(int) {
				connected = true
				for _, p := range players {
					p["online"] = false
				}
				for _, name := range online {
					key := strings.ToLower(name)
					if players[key] == nil {
						players[key] = map[string]any{"name": name, "uuid": nil, "whitelisted": false, "banned": false, "operator": false}
					}
					players[key]["online"] = true
				}
			}
		}
	}
	if !live {
		for _, player := range players {
			player["online"] = false
		}
	}
	list := []map[string]any{}
	for _, player := range players {
		list = append(list, player)
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["name"].(string) < list[j]["name"].(string) })
	return map[string]any{"revision": mcHash(revisionData), "players": list, "live": connected, "measuredAt": time.Now().UTC().Format(time.RFC3339)}, nil
}
func offlinePlayerUUID(name string) string {
	// Minecraft's offline UUID format is MD5-based by protocol, not a security credential.
	digest := md5.Sum([]byte("OfflinePlayer:" + name))
	digest[6] = (digest[6] & 15) | 48
	digest[8] = (digest[8] & 63) | 128
	value := hex.EncodeToString(digest[:])
	return value[:8] + "-" + value[8:12] + "-" + value[12:16] + "-" + value[16:20] + "-" + value[20:]
}
func minecraftPlayerAction(root *os.Root, props map[string]string, input mc.Input, live bool) (map[string]any, error) {
	if !minecraftPlayerName.MatchString(input.Name) || len(input.Reason) > 512 || strings.ContainsAny(input.Reason, "\r\n\x00") {
		return nil, errors.New("MC_PLAYER_INVALID")
	}
	commands := map[string]string{"whitelist-add": "whitelist add", "whitelist-remove": "whitelist remove", "ban": "ban", "pardon": "pardon", "kick": "kick", "op": "op", "deop": "deop"}
	command, ok := commands[input.Action]
	gameplay, gameplayAction, gameplayErr := mc.GameplayCommand(input)
	if gameplayErr != nil {
		return nil, gameplayErr
	}
	if !ok && !gameplayAction {
		return nil, errors.New("MC_PLAYER_INVALID")
	}
	snapshot, e := minecraftPlayers(root, props, false)
	if e != nil {
		return nil, e
	}
	if input.Revision == "" || input.Revision != snapshot["revision"] {
		return nil, ErrConflict
	}
	if gameplayAction {
		if !live {
			return nil, errors.New("MC_RUNNING_REQUIRED")
		}
		if props["enable-rcon"] != "true" {
			return nil, errors.New("MC_CONTROLS_REQUIRED")
		}
		reply, err := mc.RCON(props["rcon.password"], gameplay)
		if err != nil {
			return nil, err
		}
		// RCON acknowledgements are shown verbatim; acceptance is not state verification.
		return map[string]any{"commandAccepted": true, "confirmed": false, "reply": reply}, nil
	}
	if live {
		if props["enable-rcon"] != "true" {
			return nil, errors.New("MC_CONTROLS_REQUIRED")
		}
		text := command + " " + input.Name
		if input.Reason != "" && (input.Action == "kick" || input.Action == "ban") {
			text += " " + input.Reason
		}
		reply, e := mc.RCON(props["rcon.password"], text)
		if e != nil {
			return nil, e
		}
		confirmed := false
		after, err := minecraftPlayers(root, props, input.Action == "kick")
		if err == nil {
			flag, expected := "whitelisted", input.Action == "whitelist-add"
			if input.Action == "ban" || input.Action == "pardon" {
				flag, expected = "banned", input.Action == "ban"
			}
			if input.Action == "op" || input.Action == "deop" {
				flag, expected = "operator", input.Action == "op"
			}
			if input.Action == "kick" {
				flag, expected = "online", false
			}
			found := false
			for _, player := range after["players"].([]map[string]any) {
				if strings.EqualFold(player["name"].(string), input.Name) {
					found = true
					confirmed = player[flag] == expected
					break
				}
			}
			if !found && !expected {
				confirmed = input.Action != "kick" || after["live"] == true
			}
		}
		return map[string]any{"commandAccepted": true, "confirmed": confirmed, "reply": reply}, nil
	}
	if input.Action == "kick" {
		return nil, errors.New("MC_RUNNING_REQUIRED")
	}
	uuid := input.UUID
	for _, player := range snapshot["players"].([]map[string]any) {
		if strings.EqualFold(player["name"].(string), input.Name) {
			if known, ok := player["uuid"].(string); ok && minecraftUUID.MatchString(known) {
				uuid = known
				break
			}
		}
	}
	if props["online-mode"] == "false" {
		uuid = offlinePlayerUUID(input.Name)
	}
	adding := input.Action == "whitelist-add" || input.Action == "ban" || input.Action == "op"
	if adding && !minecraftUUID.MatchString(uuid) {
		return nil, errors.New("MC_PLAYER_UUID_REQUIRED")
	}
	file := "whitelist.json"
	if input.Action == "ban" || input.Action == "pardon" {
		file = "banned-players.json"
	}
	if input.Action == "op" || input.Action == "deop" {
		file = "ops.json"
	}
	entries, _, e := mcJSONList(root, file)
	if e != nil {
		return nil, e
	}
	next := []map[string]any{}
	for _, entry := range entries {
		name, _ := entry["name"].(string)
		id, _ := entry["uuid"].(string)
		if !strings.EqualFold(name, input.Name) && (uuid == "" || !strings.EqualFold(id, uuid)) {
			next = append(next, entry)
		}
	}
	if adding {
		entry := map[string]any{"uuid": uuid, "name": input.Name}
		if input.Action == "op" {
			entry["level"] = 4
			entry["bypassesPlayerLimit"] = false
		}
		if input.Action == "ban" {
			reason := input.Reason
			if reason == "" {
				reason = "Banned by service owner"
			}
			entry["created"] = time.Now().UTC().Format("2006-01-02 15:04:05 -0700")
			entry["source"] = "Tyravex"
			entry["expires"] = "forever"
			entry["reason"] = reason
		}
		next = append(next, entry)
	}
	data, e := json.MarshalIndent(next, "", "  ")
	if e != nil {
		return nil, e
	}
	if e = mcAtomic(root, file, data); e != nil {
		return nil, e
	}
	return map[string]any{"updated": input.Name}, nil
}
