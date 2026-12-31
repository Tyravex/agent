package docker

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"

	"github.com/moby/moby/api/types/network"
)

func validManagedEnvironment(line string) bool {
	key, _, ok := strings.Cut(line, "=")
	return ok && safeEnvKey.MatchString(key) && !strings.ContainsAny(line, "\x00\r\n")
}

// Environment files are short-lived files created by the installation manager.
// Never report their content or include SDK error payloads in application logs.
func readManagedEnvironment(filename string) ([]string, error) {
	fail := errors.New("invalid managed environment")
	f, err := os.Open(filename)
	if err != nil {
		return nil, fail
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 262144 {
		return nil, fail
	}
	raw, err := io.ReadAll(io.LimitReader(f, 262145))
	if err != nil || len(raw) > 262144 {
		return nil, fail
	}
	result := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		if !validManagedEnvironment(line) {
			return nil, fail
		}
		result = append(result, line)
	}
	return result, nil
}

func managedPortBinding(value string) (network.Port, network.PortBinding, error) {
	fail := errors.New("invalid managed port binding")
	split := strings.LastIndex(value, ":")
	if split < 0 {
		return network.Port{}, network.PortBinding{}, fail
	}
	host, port, err := net.SplitHostPort(value[:split])
	if err != nil || net.ParseIP(host) == nil {
		return network.Port{}, network.PortBinding{}, fail
	}
	hostPort, err := network.ParsePort(port)
	if err != nil || hostPort.Num() == 0 {
		return network.Port{}, network.PortBinding{}, fail
	}
	target, err := network.ParsePort(value[split+1:])
	if err != nil || target.Num() == 0 || (target.Proto() != network.TCP && target.Proto() != network.UDP) {
		return network.Port{}, network.PortBinding{}, fail
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return network.Port{}, network.PortBinding{}, fail
	}
	return target, network.PortBinding{HostIP: address, HostPort: port}, nil
}
