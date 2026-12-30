package protocol

import (
	"errors"
	"net/netip"
	"regexp"
	"strconv"
)

const ServiceNetworkCapability = "service.network.v1"
const ServiceAddressCapability = "service.network.addresses.v1"
const ServiceNetworkInspectionCapability = "service.network.inspect.v1"

type ServicePortBinding struct {
	HostIP        string `json:"hostIp,omitempty"`
	Name          string `json:"name"`
	Protocol      string `json:"protocol"`
	ContainerPort int    `json:"containerPort"`
	HostPort      int    `json:"hostPort"`
}

func ValidHostIP(value string) bool {
	if value == "" {
		return true
	}
	ip, err := netip.ParseAddr(value)
	return err == nil && ip.Zone() == "" && !ip.IsUnspecified() && !ip.Is4In6()
}

var networkPortName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

func ValidateServiceNetwork(payload ServiceInstallPayloadV2) error {
	if payload.Network == nil {
		return nil
	}
	if len(payload.Network) == 0 || len(payload.Network) > 8 || payload.Project.Kind == "minecraft" || payload.Project.Kind == "steam" || payload.Project.Kind == "hytale" || payload.Project.Kind == "native-game" {
		return errors.New("invalid network bindings")
	}
	names, hosts, containers := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, binding := range payload.Network {
		host, container := binding.Protocol+":"+strconv.Itoa(binding.HostPort), binding.Protocol+":"+strconv.Itoa(binding.ContainerPort)
		if !ValidHostIP(binding.HostIP) || !networkPortName.MatchString(binding.Name) || (binding.Protocol != "tcp" && binding.Protocol != "udp") || binding.HostPort < 1024 || binding.HostPort > 65535 || binding.ContainerPort < 1 || binding.ContainerPort > 65535 || names[binding.Name] || hosts[host] || containers[container] {
			return errors.New("invalid network bindings")
		}
		names[binding.Name], hosts[host], containers[container] = true, true, true
	}
	return nil
}
