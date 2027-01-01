package steamgames

import (
	"strings"
	"testing"
)

func TestRustReviewedProfileInstallBranches(t *testing.T) {
	r, _ := Lookup("tyravex.rust.vanilla")
	for _, id := range []string{"standard", "auto-wipe", "staging"} {
		script, err := r.InstallScriptForProfile(&id)
		if err != nil {
			t.Fatal(err)
		}
		branch := "public"
		if id == "staging" {
			branch = "staging"
		}
		if !strings.Contains(script, "+app_update 258550 -beta "+branch+" validate") || !strings.Contains(script, "STEAM_GAME_CONFIGURATION_INVALID") {
			t.Fatal("wrong compiled branch or installation receipt")
		}
		if strings.Contains(script, "-beta aux") || strings.Contains(script, "-beta staging") != (id == "staging") {
			t.Fatal("unexpected branch")
		}
	}
	for _, id := range []string{"aux01", "staging;quit", "../staging", ""} {
		if _, err := r.InstallScriptForProfile(&id); err == nil {
			t.Fatal("unknown profile accepted")
		}
	}
	script, err := r.InstallScriptForProfile(nil)
	if err != nil || !strings.Contains(script, "-beta public validate") {
		t.Fatal("legacy default changed")
	}
	if len(ProfileCapabilities(r)) != 1 || ProfileCapabilities(r)[0] != RustStagingCapability {
		t.Fatal("staging capability not advertised")
	}
	r.Profiles = r.Profiles[:2]
	if len(ProfileCapabilities(r)) != 0 {
		t.Fatal("old recipe claims staging")
	}
}
