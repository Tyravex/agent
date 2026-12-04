package tools

import (
	"errors"
	"regexp"
	"strconv"
)

var playerIdentifier = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
var itemIdentifier = regexp.MustCompile(`^(minecraft:)?[a-z0-9_]{1,96}$`)

// GameplayCommand accepts typed arguments, never selectors, NBT, or raw console text.
func GameplayCommand(input Input) (string, bool, error) {
	if input.Action != "teleport" && input.Action != "gamemode" && input.Action != "heal" && input.Action != "feed" && input.Action != "give" {
		return "", false, nil
	}
	invalid := errors.New("MC_PLAYER_INVALID")
	if !playerIdentifier.MatchString(input.Name) {
		return "", true, invalid
	}
	switch input.Action {
	case "teleport":
		if !playerIdentifier.MatchString(input.Target) || len(input.Values) != 0 {
			return "", true, invalid
		}
		return "tp " + input.Name + " " + input.Target, true, nil
	case "gamemode":
		mode := input.Values["mode"]
		if len(input.Values) != 1 || (mode != "survival" && mode != "creative" && mode != "adventure" && mode != "spectator") {
			return "", true, invalid
		}
		return "gamemode " + mode + " " + input.Name, true, nil
	case "heal", "feed":
		if len(input.Values) != 0 {
			return "", true, invalid
		}
		effect := "instant_health"
		if input.Action == "feed" {
			effect = "saturation"
		}
		return "effect give " + input.Name + " minecraft:" + effect + " 1 10 true", true, nil
	case "give":
		item := input.Values["item"]
		count, err := strconv.Atoi(input.Values["count"])
		if len(input.Values) != 2 || !itemIdentifier.MatchString(item) || err != nil || count < 1 || count > 64 {
			return "", true, invalid
		}
		return "give " + input.Name + " " + item + " " + strconv.Itoa(count), true, nil
	}
	return "", true, invalid
}
