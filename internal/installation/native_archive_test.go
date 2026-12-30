package installation

import (
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
)

func TestNativeArchiveUsesBothManagedIdentityPorts(t *testing.T) {
	p := protocol.ServiceInstallPayloadV2{Egg: protocol.ServiceInstallEgg{Key: "tyravex.assaultcube.vanilla"}, Project: protocol.ServiceGitProject{Kind: "native-game", RecipeID: "assaultcube", HostPort: 32170, HostIP: "127.0.0.1"}}
	bindings := runtimeBindings(p)
	if len(bindings) != 2 {
		t.Fatal(bindings)
	}
	for i, b := range bindings {
		if b.HostPort != 32170+i || b.ContainerPort != b.HostPort || b.Protocol != "udp" || b.HostIP != "127.0.0.1" {
			t.Fatal(b)
		}
	}
}
