package installation

import (
	"context"
	"errors"
	dmpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/dmp"
	"github.com/Tyravex/agent/internal/games/nativearchive/runtime/dotnet10"
	mcgalaxyRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/mcgalaxy"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"strings"
	"testing"
)

// Cold nodes must build local prerequisites before a derived image; never pull an unqualified local name.
func TestDMPAndMCGalaxyPrepareDotnetBeforeSourceRuntime(t *testing.T) {
	for _, item := range []struct{ key, image string }{{"tyravex.kerbal.darkmultiplayer", dmpRuntime.Image}, {"tyravex.classicube.mcgalaxy", mcgalaxyRuntime.Image}} {
		t.Run(item.key, func(t *testing.T) {
			var builds []string
			m, err := NewManager("node-1", "test", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
				all := strings.Join(args, " ")
				if all == "info --format {{.OSType}}/{{.Architecture}}" {
					return "linux/amd64", nil
				}
				if strings.HasPrefix(all, "image inspect") {
					return "", errors.New("missing")
				}
				if args[0] == "build" {
					builds = append(builds, args[2])
					return "", nil
				}
				t.Fatal("unexpected operation", args)
				return "", nil
			})
			if err != nil {
				t.Fatal(err)
			}
			p := testPayload(t)
			p.Egg.Key = item.key
			p.Project.Kind = "native-game"
			if err = m.prepareDedicatedRuntime(context.Background(), p); err != nil {
				t.Fatal(err)
			}
			if len(builds) != 3 || builds[0] != steamgames.RuntimeImage || builds[1] != dotnet10.Image || builds[2] != item.image {
				t.Fatal(builds)
			}
			if steamRuntimeImage(p) != item.image {
				t.Fatal("wrong selected runtime")
			}
		})
	}
}
