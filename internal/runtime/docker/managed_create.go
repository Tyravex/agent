package docker

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/docker/go-units"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// managedCreateOptions accepts only the fixed flags emitted by the installation
// manager. Keep service stdin open across independent, short-lived API attaches:
// Docker CLI create -i sets StdinOnce=true even with explicit output attachments.
// Unknown flags fail closed instead of silently losing a sandbox/resource option.
func managedCreateOptions(args []string) (client.ContainerCreateOptions, error) {
	fail := errors.New("invalid managed container configuration")
	result := client.ContainerCreateOptions{
		Config: &container.Config{Labels: map[string]string{}, ExposedPorts: network.PortSet{}},
		HostConfig: &container.HostConfig{Tmpfs: map[string]string{}, PortBindings: network.PortMap{},
			LogConfig: container.LogConfig{Type: "json-file", Config: map[string]string{}}},
	}
	if len(args) < 3 || len(args) > 256 || args[0] != "container" || args[1] != "create" {
		return result, fail
	}
	c, h := result.Config, result.HostConfig
	for i := 2; i < len(args); i++ {
		flag := args[i]
		if !strings.HasPrefix(flag, "--") {
			c.Image, c.Cmd = flag, append([]string(nil), args[i+1:]...)
			break
		}
		switch flag {
		case "--interactive":
			c.OpenStdin = true
			continue
		case "--tty":
			c.Tty = true
			continue
		case "--init":
			on := true
			h.Init = &on
			continue
		case "--read-only":
			h.ReadonlyRootfs = true
			continue
		}
		i++
		if i >= len(args) {
			return result, fail
		}
		value := args[i]
		switch flag {
		case "--name":
			result.Name = value
		case "--label":
			key, val, ok := strings.Cut(value, "=")
			if !ok || key == "" {
				return result, fail
			}
			c.Labels[key] = val
		case "--memory", "--memory-swap":
			n, err := units.RAMInBytes(value)
			if err != nil || n <= 0 {
				return result, fail
			}
			if flag == "--memory" {
				h.Memory = n
			} else {
				h.MemorySwap = n
			}
		case "--cpus":
			n, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || n > 1024 {
				return result, fail
			}
			h.NanoCPUs = int64(math.Round(n * 1e9))
		case "--pids-limit":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n <= 0 {
				return result, fail
			}
			h.PidsLimit = &n
		case "--ulimit":
			u, err := units.ParseUlimit(value)
			if err != nil {
				return result, fail
			}
			h.Ulimits = append(h.Ulimits, &container.Ulimit{Name: u.Name, Soft: u.Soft, Hard: u.Hard})
		case "--security-opt":
			h.SecurityOpt = append(h.SecurityOpt, value)
		case "--cap-drop":
			h.CapDrop = append(h.CapDrop, value)
		case "--tmpfs":
			target, options, ok := strings.Cut(value, ":")
			if !ok || !strings.HasPrefix(target, "/") {
				return result, fail
			}
			h.Tmpfs[target] = options
		case "--log-opt":
			key, val, ok := strings.Cut(value, "=")
			if !ok || (key != "max-size" && key != "max-file") {
				return result, fail
			}
			h.LogConfig.Config[key] = val
		case "--restart":
			h.RestartPolicy.Name = container.RestartPolicyMode(value)
			if container.ValidateRestartPolicy(h.RestartPolicy) != nil {
				return result, fail
			}
		case "--user":
			c.User = value
		case "--mount":
			m, err := managedVolumeMount(value)
			if err != nil {
				return result, fail
			}
			h.Mounts = append(h.Mounts, m)
		case "--workdir":
			c.WorkingDir = value
		case "--env":
			if !validManagedEnvironment(value) {
				return result, fail
			}
			c.Env = append(c.Env, value)
		case "--env-file":
			env, err := readManagedEnvironment(value)
			if err != nil {
				return result, fail
			}
			c.Env = append(c.Env, env...)
		case "--stop-timeout":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 600 {
				return result, fail
			}
			c.StopTimeout = &n
		case "--stop-signal":
			c.StopSignal = value
		case "--publish":
			port, binding, err := managedPortBinding(value)
			if err != nil {
				return result, fail
			}
			c.ExposedPorts[port] = struct{}{}
			h.PortBindings[port] = append(h.PortBindings[port], binding)
		case "--entrypoint":
			c.Entrypoint = []string{value}
		default:
			return result, fail
		}
	}
	if !strings.HasPrefix(result.Name, "tyravex-") || !safeID.MatchString(strings.TrimPrefix(result.Name, "tyravex-")) ||
		c.Labels["dev.tyravex.managed"] != "true" || c.Labels["dev.tyravex.service"] != strings.TrimPrefix(result.Name, "tyravex-") ||
		!safeID.MatchString(c.Labels["dev.tyravex.node"]) || c.Image == "" || strings.HasPrefix(c.Image, "-") ||
		!c.OpenStdin || c.User != "1000:1000" || !h.ReadonlyRootfs || h.Memory <= 0 || h.NanoCPUs <= 0 ||
		len(c.Entrypoint) != 1 || len(h.Mounts) != 1 || h.Mounts[0].Source != "tyravex-data-"+c.Labels["dev.tyravex.service"] {
		return result, fail
	}
	// No attached stream is part of creation. Console input connects separately.
	c.StdinOnce, c.AttachStdin, c.AttachStdout, c.AttachStderr = false, false, false, false
	return result, nil
}

func managedVolumeMount(value string) (mount.Mount, error) {
	m := mount.Mount{Type: mount.TypeVolume, VolumeOptions: &mount.VolumeOptions{}}
	fail := errors.New("invalid managed volume")
	for _, field := range strings.Split(value, ",") {
		key, val, hasValue := strings.Cut(field, "=")
		switch key {
		case "type":
			if val != "volume" {
				return m, fail
			}
		case "source":
			m.Source = val
		case "target":
			m.Target = val
		case "volume-nocopy":
			if hasValue {
				return m, fail
			}
			m.VolumeOptions.NoCopy = true
		default:
			return m, fail
		}
	}
	if !strings.HasPrefix(m.Source, "tyravex-data-") || m.Target != "/app" || !m.VolumeOptions.NoCopy {
		return m, fail
	}
	return m, nil
}

func (r *Runtime) createManagedContainer(ctx context.Context, args []string) (string, error) {
	options, err := managedCreateOptions(args)
	if err != nil {
		return "", err
	}
	local, err := NewLocalClient(r.host)
	if err != nil {
		return "", errors.New("managed Docker operation failed")
	}
	defer local.Close()
	created, err := local.api.ContainerCreate(ctx, options)
	if err != nil {
		return "", errors.New("managed Docker operation failed")
	}
	return created.ID + "\n", nil
}
