package software

import "testing"

func TestCanvasPinnedArtifactBoundary(t *testing.T) {
	a := paperArtifact("jar")
	a.Engine = "canvas"
	a.Version = "1070"
	a.GameVersion = "26.3"
	a.URL = "https://jenkins.canvasmc.io/job/Canvas/1070/artifact/canvas-server/build/libs/canvas-build.1070.jar"
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Artifact){
		func(v *Artifact) { v.Version = "1071" }, func(v *Artifact) { v.GameVersion = "1.21.8" },
		func(v *Artifact) { v.URL += "?download=1" }, func(v *Artifact) { v.URL += "#fragment" },
		func(v *Artifact) { v.URL = "https://localhost/server.jar" }, func(v *Artifact) { v.SHA256 = "" },
		func(v *Artifact) { v.Bytes = 513 * 1048576 }, func(v *Artifact) { v.Version = "0001" },
	} {
		invalid := a
		change(&invalid)
		if invalid.Validate() == nil {
			t.Fatal("invalid Canvas artifact accepted")
		}
	}
}
