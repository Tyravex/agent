package docker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/network"
)

func managedCreateFixture(t *testing.T) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "environment")
	if err := os.WriteFile(file, []byte("PRIVATE_TOKEN=synthetic-secret\nEMPTY=\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return []string{"container", "create", "--name", "tyravex-fixture", "--label", "dev.tyravex.managed=true",
		"--label", "dev.tyravex.service=fixture", "--label", "dev.tyravex.node=node",
		"--memory", "1024m", "--memory-swap", "1024m", "--cpus", "0.25", "--pids-limit", "256", "--ulimit", "core=0:0",
		"--security-opt", "no-new-privileges:true", "--cap-drop", "ALL", "--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,size=64m",
		"--log-opt", "max-size=10m", "--log-opt", "max-file=2", "--interactive", "--restart", "no", "--user", "1000:1000",
		"--mount", "type=volume,source=tyravex-data-fixture,target=/app,volume-nocopy", "--workdir", "/app/project",
		"--env", "HOME=/tmp", "--env-file", file, "--init", "--tty", "--stop-signal", "SIGINT", "--stop-timeout", "60",
		"--publish", "127.0.0.1:32554:11753/tcp", "--publish", "[::1]:32554:11753/udp",
		"--entrypoint", "python3", "reviewed-runtime:fixture", "-c", "print('fixture')"}
}

func TestManagedCreateKeepsStdinAndSandboxAcrossSeparateAttaches(t *testing.T) {
	got, err := managedCreateOptions(managedCreateFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	c, h := got.Config, got.HostConfig
	if !c.OpenStdin || c.StdinOnce || c.AttachStdin || c.AttachStdout || c.AttachStderr {
		t.Fatal("stdin must survive independent attaches")
	}
	if !c.Tty || h.Init == nil || !*h.Init || c.User != "1000:1000" || !h.ReadonlyRootfs || h.Memory != 1024*1024*1024 ||
		h.MemorySwap != h.Memory || h.NanoCPUs != 250000000 || h.PidsLimit == nil || *h.PidsLimit != 256 ||
		len(h.Ulimits) != 1 || h.Ulimits[0].Name != "core" || h.Ulimits[0].Soft != 0 || h.Ulimits[0].Hard != 0 ||
		len(h.CapDrop) != 1 || h.CapDrop[0] != "ALL" || len(h.SecurityOpt) != 1 || h.SecurityOpt[0] != "no-new-privileges:true" ||
		h.Tmpfs["/tmp"] != "rw,nosuid,nodev,size=64m" || h.LogConfig.Config["max-size"] != "10m" || h.LogConfig.Config["max-file"] != "2" {
		t.Fatal("sandbox or limits changed")
	}
	if len(h.Mounts) != 1 || !h.Mounts[0].VolumeOptions.NoCopy || h.Mounts[0].Target != "/app" || h.Mounts[0].Source != "tyravex-data-fixture" ||
		c.WorkingDir != "/app/project" || c.StopSignal != "SIGINT" || *c.StopTimeout != 60 || c.Entrypoint[0] != "python3" ||
		c.Image != "reviewed-runtime:fixture" || len(c.Cmd) != 2 || len(c.Env) != 3 || c.Env[1] != "PRIVATE_TOKEN=synthetic-secret" {
		t.Fatal("application or environment changed")
	}
	tcp := h.PortBindings[network.MustParsePort("11753/tcp")]
	udp := h.PortBindings[network.MustParsePort("11753/udp")]
	if len(tcp) != 1 || tcp[0].HostIP.String() != "127.0.0.1" || tcp[0].HostPort != "32554" || len(udp) != 1 || udp[0].HostIP.String() != "::1" {
		t.Fatal("authoritative bindings changed")
	}
}

func TestManagedCreateFailsClosed(t *testing.T) {
	for _, change := range []struct{ from, to string }{
		{"--interactive", "--privileged"}, {"--cap-drop", "--cap-add"}, {"1024m", "invalid"}, {"0.25", "NaN"},
		{"0.25", "Inf"}, {"256", "0"}, {"--read-only", "--unknown"}, {"1000:1000", "0:0"},
		{"dev.tyravex.node=node", "dev.tyravex.node=../node"}, {"dev.tyravex.managed=true", "dev.tyravex.managed=false"},
		{"type=volume,source=tyravex-data-fixture,target=/app,volume-nocopy", "type=bind,source=/,target=/app,volume-nocopy"},
		{"type=volume,source=tyravex-data-fixture,target=/app,volume-nocopy", "type=volume,source=tyravex-data-other,target=/app,volume-nocopy"},
		{"127.0.0.1:32554:11753/tcp", "0.0.0.0:0:11753/tcp"},
		{"[::1]:32554:11753/udp", "[::1]:32554:11753/sctp"}, {"--env", "--device"},
	} {
		t.Run(change.to, func(t *testing.T) {
			args := managedCreateFixture(t)
			for i, s := range args {
				if s == change.from {
					args[i] = change.to
					break
				}
			}
			_, err := managedCreateOptions(args)
			if err == nil || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("invalid configuration must fail without exposing secrets")
			}
		})
	}
}

func TestManagedEnvironmentRejectsSpecialFilesAndOversize(t *testing.T) {
	for _, data := range []string{"BAD-KEY=secret\n", "TOKEN=x\x00y\n", strings.Repeat("x", 262145)} {
		file := filepath.Join(t.TempDir(), "environment")
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readManagedEnvironment(file); err == nil {
			t.Fatal("invalid environment accepted")
		}
	}
	if _, err := readManagedEnvironment(t.TempDir()); err == nil {
		t.Fatal("directory accepted")
	}
}
