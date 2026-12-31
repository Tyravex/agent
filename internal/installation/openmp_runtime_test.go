package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	openmpRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/openmp"
	"strings"
	"testing"
)

func TestOpenMPPreparesNativeBaseBeforeCompatibilityLayer(t *testing.T) {
	var labels []string
	m, err := NewManager("node-1", "test", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		all := strings.Join(args, " ")
		if all == "info --format {{.OSType}}/{{.Architecture}}" {
			return "linux/amd64", nil
		}
		if strings.HasPrefix(all, "image inspect") {
			return "", errors.New("missing")
		}
		if args[0] == "build" {
			labels = append(labels, args[2])
			return "", nil
		}
		t.Fatal("unexpected runtime operation", args)
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p := testPayload(t)
	p.Egg.Key = "tyravex.openmp.vanilla"
	p.Project.Kind = "native-game"
	if err = m.prepareDedicatedRuntime(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if len(labels) != 2 || labels[0] != nativearchive.RuntimeImage || labels[1] != openmpRuntime.Image {
		t.Fatal(labels)
	}
	if steamRuntimeImage(p) != openmpRuntime.Image {
		t.Fatal("wrong open.mp runtime")
	}
	p.Egg.Key = "tyravex.gtac.vanilla"
	if steamRuntimeImage(p) != nativearchive.RuntimeImage {
		t.Fatal("native ELF regression")
	}
}

func TestTransferredOpenMPBuildsDerivedImagesWithoutRegistryPull(t *testing.T) {
	m, err := NewManager("node-1", "test", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		all := strings.Join(args, " ")
		if all == "info --format {{.OSType}}/{{.Architecture}}" {
			return "linux/amd64", nil
		}
		if strings.HasPrefix(all, "image inspect") {
			if strings.Contains(all, openmpRuntime.Image) {
				return openmpRuntime.Label, nil
			}
			return "native-steam-v6", nil
		}
		t.Fatal("unexpected transfer operation; derived images must not be pulled", args)
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p := testPayload(t)
	p.Egg.Key = "tyravex.openmp.vanilla"
	p.Project.Kind = "native-game"
	if err = m.prepareTransferRuntime(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}
