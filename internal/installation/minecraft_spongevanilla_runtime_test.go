package installation

import (
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
	"testing"
)

func TestSpongeVanillaAlwaysUsesPlainConsoleBeforeJar(t *testing.T) {
	p := protocol.ServiceGitProject{JavaMajor: 25, SoftwareArtifact: &software.Artifact{Engine: "spongevanilla"}}
	args := strings.Join(minecraftProjectArguments(p), " ")
	if !strings.Contains(args, "-Dterminal.jline=false -Dterminal.ansi=false") || strings.Index(args, "-Dterminal.jline=false") > strings.Index(args, "-jar") {
		t.Fatal(args)
	}
	p.SoftwareArtifact.Engine = "vanilla"
	if strings.Contains(strings.Join(minecraftProjectArguments(p), " "), "terminal.jline") {
		t.Fatal("Sponge flags leaked to another engine")
	}
}
