package tools

import "testing"

func TestGameplayCommandRejectsCommandInjection(t *testing.T) {
	for _, input := range []Input{
		{Name: "@a", Action: "heal"},
		{Name: "Alex", Action: "teleport", Target: "@a"},
		{Name: "Alex", Action: "give", Values: map[string]string{"item": "stone{foo:1}", "count": "1"}},
		{Name: "Alex", Action: "give", Values: map[string]string{"item": "stone", "count": "65"}},
		{Name: "Alex", Action: "gamemode", Values: map[string]string{"mode": "creative\nstop"}},
	} {
		if _, handled, err := GameplayCommand(input); !handled || err == nil {
			t.Fatalf("accepted unsafe action: %#v", input)
		}
	}
}
func TestGameplayCommands(t *testing.T) {
	cases := []struct {
		input Input
		want  string
	}{
		{Input{Name: "Alex", Action: "teleport", Target: "Steve"}, "tp Alex Steve"},
		{Input{Name: "Alex", Action: "gamemode", Values: map[string]string{"mode": "survival"}}, "gamemode survival Alex"},
		{Input{Name: "Alex", Action: "heal"}, "effect give Alex minecraft:instant_health 1 10 true"},
		{Input{Name: "Alex", Action: "feed"}, "effect give Alex minecraft:saturation 1 10 true"},
		{Input{Name: "Alex", Action: "give", Values: map[string]string{"item": "minecraft:stone", "count": "64"}}, "give Alex minecraft:stone 64"},
	}
	for _, tc := range cases {
		got, handled, err := GameplayCommand(tc.input)
		if err != nil || !handled || got != tc.want {
			t.Fatalf("got %q (%v), want %q", got, err, tc.want)
		}
	}
}
