package protocol

import "testing"

func TestOptionalNetworkContract(t *testing.T) {
	valid := ServicePortBinding{Name: "http", Protocol: "tcp", HostPort: 3800, ContainerPort: 3000}
	payload := ServiceInstallPayloadV2{Project: ServiceGitProject{Kind: "files"}, Network: []ServicePortBinding{valid}}
	if err := ValidateServiceNetwork(payload); err != nil {
		t.Fatal(err)
	}
	for _, ports := range [][]ServicePortBinding{{}, {valid, valid}, {{Name: "http", Protocol: "tcp", HostPort: 80, ContainerPort: 3000}}, {{Name: "../bad", Protocol: "tcp", HostPort: 3800, ContainerPort: 3000}}} {
		payload.Network = ports
		if ValidateServiceNetwork(payload) == nil {
			t.Fatal("invalid mapping accepted", ports)
		}
	}
	payload.Network = []ServicePortBinding{valid}
	for _, kind := range []string{"minecraft", "steam"} {
		payload.Project.Kind = kind
		if ValidateServiceNetwork(payload) == nil {
			t.Fatal("duplicate game mapping accepted")
		}
	}
	payload.Network = nil
	if ValidateServiceNetwork(payload) != nil {
		t.Fatal("legacy payload rejected")
	}
}
