package software

import "testing"

func TestFoliaArtifactIdentityAndOfficialBoundary(t *testing.T) {
	a := paperArtifact("jar")
	a.Engine, a.GameVersion, a.Version = "folia", "1.21.8", "6"
	a.URL = "https://fill-data.papermc.io/v1/objects/" + a.SHA256 + "/folia-1.21.8-6.jar"
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Artifact){
		func(v *Artifact) { v.URL += "?download=1" },
		func(v *Artifact) { v.GameVersion = "1.21.7" },
		func(v *Artifact) { v.Version = "7" },
		func(v *Artifact) { v.URL = "https://localhost/folia-1.21.8-6.jar" },
		func(v *Artifact) { v.SHA256 = "" },
	} {
		invalid := a
		change(&invalid)
		if invalid.Validate() == nil {
			t.Fatal("invalid Folia artifact accepted", invalid)
		}
	}
}
