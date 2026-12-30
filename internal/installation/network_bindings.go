package installation

import (
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"net"
	"strconv"
)

func runtimeBindings(payload protocol.ServiceInstallPayloadV2) []protocol.ServicePortBinding {
	if recipe, ok := nativearchive.Lookup(payload.Egg.Key); ok {
		result := []protocol.ServicePortBinding{}
		for _, p := range recipe.Ports {
			port := payload.Project.HostPort + p.HostOffset
			result = append(result, protocol.ServicePortBinding{Name: p.Name, Protocol: p.Protocol, ContainerPort: port, HostPort: port, HostIP: payload.Project.HostIP})
		}
		return result
	}
	if recipe, ok := steamgames.Lookup(payload.Egg.Key); ok {
		result := []protocol.ServicePortBinding{}
		for _, p := range recipe.Ports {
			port := payload.Project.HostPort + p.HostOffset
			result = append(result, protocol.ServicePortBinding{Name: p.Name, Protocol: p.Protocol, ContainerPort: port, HostPort: port, HostIP: payload.Project.HostIP})
		}
		return result
	}
	if payload.Project.Kind == "minecraft" || payload.Project.Kind == "minecraft-proxy" {
		return []protocol.ServicePortBinding{{Name: "game", Protocol: "tcp", ContainerPort: 25565, HostPort: payload.Project.HostPort, HostIP: payload.Project.HostIP}}
	}
	if payload.Project.Kind == "hytale" {
		return []protocol.ServicePortBinding{{Name: "game", Protocol: "udp", ContainerPort: 5520, HostPort: payload.Project.HostPort, HostIP: payload.Project.HostIP}}
	}
	if payload.Project.Kind == "steam" && payload.Project.AppID == 294420 {
		result := []protocol.ServicePortBinding{{Name: "game", Protocol: "tcp", ContainerPort: 26900, HostPort: payload.Project.HostPort, HostIP: payload.Project.HostIP}}
		for i, name := range []string{"game-udp", "game-udp-1", "game-udp-2", "game-udp-3"} {
			result = append(result, protocol.ServicePortBinding{Name: name, Protocol: "udp", ContainerPort: 26900 + i, HostPort: payload.Project.HostPort + i, HostIP: payload.Project.HostIP})
		}
		return result
	}
	if payload.Project.Kind == "steam" {
		return []protocol.ServicePortBinding{{Name: "game", Protocol: "udp", ContainerPort: 2456, HostPort: payload.Project.HostPort, HostIP: payload.Project.HostIP}, {Name: "query", Protocol: "udp", ContainerPort: 2457, HostPort: payload.Project.HostPort + 1, HostIP: payload.Project.HostIP}}
	}
	return payload.Network
}

func publishBinding(binding protocol.ServicePortBinding) string {
	host := binding.HostIP
	if host == "" {
		host = "0.0.0.0"
	}
	return net.JoinHostPort(host, strconv.Itoa(binding.HostPort)) + ":" + strconv.Itoa(binding.ContainerPort) + "/" + binding.Protocol
}

func bindMatches(expected, actual string) bool {
	if expected == "" {
		return actual == "" || actual == "0.0.0.0" || actual == "::"
	}
	left, right := net.ParseIP(expected), net.ParseIP(actual)
	return left != nil && right != nil && left.Equal(right)
}
