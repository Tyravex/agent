package software

import (
	"encoding/json"
	"testing"
)

func TestArclightReviewedArtifactBoundary(t *testing.T) {
	var recipe struct{ Profiles []struct{ Artifact Artifact } }
	if err := json.Unmarshal(arclightRecipeJSON, &recipe); err != nil {
		t.Fatal(err)
	}
	if len(recipe.Profiles) != 2 {
		t.Fatal("exactly two reviewed profiles required")
	}
	for _, profile := range recipe.Profiles {
		a := profile.Artifact
		if err := a.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, change := range []func(*Artifact){func(a *Artifact) { a.Loader = "forge" }, func(a *Artifact) { a.GameVersion = "26.3" }, func(a *Artifact) { a.SHA256 = "" }, func(a *Artifact) { a.Bytes++ }, func(a *Artifact) { a.URL += "?x=1" }, func(a *Artifact) { a.Installer = "remote" }} {
			invalid := a
			change(&invalid)
			if invalid.Validate() == nil {
				t.Fatal("unreviewed artifact accepted", invalid.Engine, invalid.Loader)
			}
		}
		if !softwareDownloadHost(a, "release-assets.githubusercontent.com", "github.com") || softwareDownloadHost(a, "localhost", "github.com") {
			t.Fatal("invalid download redirect boundary")
		}
	}
}
