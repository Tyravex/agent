package steamgames

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRecipesMatchPanelDefinitions(t *testing.T) {
	// Developers with the full workspace catch drift; standalone agent CI still validates embedded recipes.
	sibling := filepath.Join("..", "..", "..", "..", "panel", "packages", "types", "src", "services", "games", "steam", "recipes")
	for _, r := range All() {
		raw, err := os.ReadFile(filepath.Join(sibling, r.ID+".json"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var source Recipe
		if err = json.Unmarshal(raw, &source); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(source, r) {
			t.Fatalf("panel/agent recipe drift: %s", r.ID)
		}
	}
}
func TestEnvironmentDefaultsAndBoundaries(t *testing.T) {
	r, ok := Lookup("tyravex.americasarmy.provinggrounds")
	if !ok {
		t.Fatal("missing recipe")
	}
	values, err := r.Environment(map[string]string{})
	if err != nil || values["SERVER_NAME"] != "Tyravex" {
		t.Fatal(values, err)
	}
	for _, input := range []map[string]string{{"PORT": "22"}, {"SERVER_NAME": "name\nPORT=22"}, {"SERVER_NAME": strings.Repeat("ą", 51)}} {
		if _, err = r.Environment(input); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
	if _, err = r.Environment(map[string]string{"SERVER_NAME": "Friends; $(id)"}); err != nil {
		t.Fatal("literal argument rejected", err)
	}
	if r.LastPort() != 65533 {
		t.Fatal("wrong upper port boundary")
	}
	if strings.Contains(r.InstallScript(), "Friends") || !strings.Contains(r.InstallScript(), "+app_update 203300 validate") {
		t.Fatal("installer is not fixed")
	}
}
