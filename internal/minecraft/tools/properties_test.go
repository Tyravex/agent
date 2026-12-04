package tools

import (
	"strings"
	"testing"
)

func TestPropertiesRoundTripPreservesCommentsUnknownAndUnicode(t *testing.T) {
	original := []byte("# custom comment\r\nunknown.key=keep\\\r\n  me\r\nmotd=old\r\nmotd=duplicate\r\nserver-port=25565\r\n")
	next, err := Patch(original, map[string]string{"motd": "§aWitaj zażółć 🐉\nSecond line"})
	if err != nil {
		t.Fatal(err)
	}
	values, err := Parse(next)
	if err != nil || values["motd"] != "§aWitaj zażółć 🐉\nSecond line" || values["unknown.key"] != "keepme" || values["server-port"] != "25565" {
		t.Fatalf("lost values: %#v %v", values, err)
	}
	if !strings.Contains(string(next), "# custom comment") || strings.Count(string(next), "motd=") != 1 {
		t.Fatal("lost comment or retained shadow value")
	}
}
func TestPropertiesRejectMalformedUnicodeAndManagedKeys(t *testing.T) {
	for _, value := range []string{`motd=\uD800`, `motd=\uZZZZ`, `motd=\uDC00`, strings.Repeat("x", 65537)} {
		if _, err := Parse([]byte(value)); err == nil {
			t.Fatal("accepted malformed input")
		}
	}
	for key, value := range map[string]string{"rcon.password": "secret", "server-port": "25566", "online-mode": "false", "level-name": "../../escape", "view-distance": "33", "motd": "one\ntwo\nthree", "pvp": "yes"} {
		if ValidateValues(map[string]string{key: value}) == nil {
			t.Fatalf("accepted %s", key)
		}
	}
	if err := ValidateValues(map[string]string{"max-players": "100", "motd": "§bSafe\nSecond"}); err != nil {
		t.Fatal(err)
	}
}
