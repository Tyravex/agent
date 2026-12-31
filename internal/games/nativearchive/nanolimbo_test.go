package nativearchive

import (
	"strings"
	"testing"
)

func TestNanoLimboReviewedLobbyBoundary(t *testing.T) {
	recipe, ok := Lookup("tyravex.nanolimbo.vanilla")
	if !ok || recipe.JavaMajor != 21 || recipe.Artifact.MainClass != "ua.nanit.limbo.NanoLimbo" || recipe.Artifact.Bytes != 5447859 || recipe.MemoryMB != 256 || recipe.StopCommand != "stop" || !recipe.ConsoleInput || len(recipe.Ports) != 1 || recipe.Ports[0].Protocol != "tcp" || recipe.Ports[0].ContainerPort != 25565 || recipe.LastPort() != 65535 {
		t.Fatal("unreviewed NanoLimbo contract")
	}
	if Capability(recipe) != "service.native-archive.nanolimbo.v1" {
		t.Fatal("wrong capability")
	}
	for _, values := range []map[string]string{{"PORT": "1"}, {"MAX_PLAYERS": "0"}, {"MAX_PLAYERS": "257"}, {"SERVER_NAME": "a\nport: 1"}} {
		if _, err := recipe.Environment(values); err == nil {
			t.Fatal("unsafe lobby fields accepted")
		}
	}
	if values, err := recipe.Environment(nil); err != nil || values["MAX_PLAYERS"] != "16" {
		t.Fatal(values, err)
	}
	launcher := LauncherFor(recipe)
	if !strings.Contains(launcher, "def configure_nanolimbo") || !strings.Contains(launcher, "def supervise_application") || strings.Contains(launcher, "def configure_impostor") || strings.Contains(launcher, "def configure_limbo(") {
		t.Fatal("unrelated game code or missing adapter")
	}
	if len(launcher) > 26000 {
		t.Fatal("launcher exceeds Windows CreateProcess argument budget")
	}
}
