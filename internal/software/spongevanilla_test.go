package software

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpongeVanillaRejectsSubstitutedArtifacts(t *testing.T) {
	var recipe struct {
		Artifact Artifact `json:"artifact"`
	}
	if json.Unmarshal(spongeVanillaRecipeJSON, &recipe) != nil {
		t.Fatal("recipe")
	}
	if err := recipe.Artifact.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Artifact){
		func(a *Artifact) { a.URL += "?download=1" },
		func(a *Artifact) { a.URL = strings.Replace(a.URL, "-universal.jar", ".jar", 1) },
		func(a *Artifact) { a.GameVersion = "26.3" },
		func(a *Artifact) { a.Version = "22.0.0-RC3129" },
		func(a *Artifact) { a.Bytes++ },
		func(a *Artifact) { a.SHA256 = strings.Repeat("a", 64) },
		func(a *Artifact) { a.Loader = "forge" },
	} {
		a := recipe.Artifact
		mutate(&a)
		if a.Validate() == nil {
			t.Fatal("substituted Sponge artifact accepted", a.URL)
		}
	}
}
