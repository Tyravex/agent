package steamgames

import (
	"encoding/json"
	"testing"
)

func TestRuntimeProfileSelectionIsAllowlistedAndRetainsRecipe(t *testing.T) {
	r := Recipe{ID: "profile-fixture", Binary: "native server", Profiles: []Profile{{ID: "nations"}, {ID: "frontlines"}}}
	for _, selected := range []string{"", "nations", "frontlines"} {
		var profile *string
		if selected != "" {
			profile = &selected
		}
		raw, err := r.LaunchConfiguration(profile)
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ ID, Binary, SelectedProfile string }
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		want := selected
		if want == "" {
			want = "nations"
		}
		if result.ID != r.ID || result.Binary != r.Binary || result.SelectedProfile != want {
			t.Fatal("runtime selection changed the compiled recipe or ignored its selected profile")
		}
	}
	for _, unknown := range []string{"", "unknown", "../outside", "frontlines\n"} {
		if _, err := r.LaunchConfiguration(&unknown); err == nil {
			t.Fatal("unreviewed profile accepted")
		}
	}
	plain := Recipe{ID: "without-profiles", Binary: "native"}
	raw, err := plain.LaunchConfiguration(nil)
	if err != nil {
		t.Fatal(err)
	}
	expected, _ := json.Marshal(plain)
	if string(raw) != string(expected) {
		t.Fatal("recipes without profiles must retain their launch metadata")
	}
}
