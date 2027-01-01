package installation

import (
	"context"
	"errors"
	assettoRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/assetto"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"strings"
	"testing"
)

func TestAssettoColdRuntimeBuildOrder(t *testing.T) {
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
	p.Egg.Key = "tyravex.assetto.server"
	p.Project.Kind = "native-game"
	if err = m.prepareDedicatedRuntime(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if len(builds) != 2 || builds[0] != steamgames.RuntimeImage || builds[1] != assettoRuntime.Image {
		t.Fatal(builds)
	}
	if steamRuntimeImage(p) != assettoRuntime.Image {
		t.Fatal("wrong selected runtime")
	}
}
