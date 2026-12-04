package tools

import (
	"bytes"
	"strings"
	"testing"
)

func TestManagedNetworkCanonicalizesJavaProperties(t *testing.T) {
	for _, input := range []string{
		"server-port=12345\nserver-ip=192.0.2.1\nenable-query=true\nrcon.port=12346\n",
		"server-port:12345\nserver\\-port = 12346\nserver-\\u0070ort\t12347\n",
		"server-\\\n  port=12345\nserver-port=12346\rserver-port=12347\r\n",
		"# A comment ending in a backslash\\\nserver-port=12345\n",
		"\\\nserver-port=12345\n",
		"",
	} {
		t.Run(input, func(t *testing.T) {
			input += "# Custom settings\nmotd=::Example=Server\nunknown.key=keep\\\n me\n"
			next, err := NormalizeNetwork([]byte(input), map[string]string{})
			if err != nil {
				t.Fatal(err)
			}
			values, err := Parse(next)
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{"server-port": GamePort, "server-ip": "", "enable-query": "false", "query.port": GamePort, "rcon.port": RCONPort, "broadcast-rcon-to-ops": "false", "enable-rcon": "false", "motd": "::Example=Server", "unknown.key": "keepme"} {
				if values[key] != want {
					t.Fatalf("%s: got %q, want %q", key, values[key], want)
				}
			}
			if !strings.Contains(string(next), "# Custom settings") || strings.Count(string(next), "server-port=") != 1 {
				t.Fatal("lost comments or retained duplicate network keys")
			}
			again, err := NormalizeNetwork(next, map[string]string{})
			if err != nil || !bytes.Equal(again, next) {
				t.Fatal("normalization is not idempotent", err)
			}
		})
	}
}

func TestManagedNetworkPreservesExplicitControlsOnlyFromTrustedPreviousFile(t *testing.T) {
	secret := strings.Repeat("a", 64)
	for _, enabled := range []string{"true", "false"} {
		next, err := NormalizeNetwork([]byte("enable-rcon=true\nrcon.password=untrusted\nrcon.port=12345\n"), map[string]string{"enable-rcon": enabled, "rcon.password": secret})
		if err != nil {
			t.Fatal(err)
		}
		values, _ := Parse(next)
		if values["enable-rcon"] != enabled || values["rcon.password"] != secret || values["rcon.port"] != RCONPort {
			t.Fatal("replacement changed private controls")
		}
	}
}

func TestPropertiesJavaSeparatorsAndContinuations(t *testing.T) {
	values, err := Parse([]byte("a==keep\rb : :keep\nf\f=keep\nescaped\\ key:value\nempty=\n\\\ncontinued=value\n"))
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"a": "=keep", "b": ":keep", "f": "keep", "escaped key": "value", "empty": "", "continued": "value"} {
		if got, exists := values[key]; !exists || got != value {
			t.Fatalf("%q: %q != %q", key, got, value)
		}
	}
}
