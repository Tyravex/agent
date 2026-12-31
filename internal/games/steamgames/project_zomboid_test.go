package steamgames

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestProjectZomboidCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.projectzomboid.vanilla")
	if !ok || r.AppID != 380870 || r.Binary != "jre64/bin/java" || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || r.StopTimeoutSeconds != 120 || r.MemoryMB != 4096 {
		t.Fatal("wrong native Project Zomboid contract")
	}
	if r.LastPort() != 65534 || len(r.Ports) != 2 || r.Ports[1].HostOffset != 1 {
		t.Fatal("both allocated UDP ports required")
	}
	if !strings.Contains(r.InstallScript(), "+@sSteamCmdForcePlatformType linux +app_update 380870 -beta public validate") {
		t.Fatal("unreviewed branch")
	}
	for _, values := range []map[string]string{nil, {"ADMIN_PASSWORD": "short"}, {"ADMIN_PASSWORD": "isolated-dummy-password", "WORLD_NAME": "../world"}, {"ADMIN_PASSWORD": "isolated-dummy-password", "MAX_PLAYERS": "33"}, {"ADMIN_PASSWORD": "isolated-dummy-password", "PORT": "1"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unreviewed configuration", values)
		}
	}
	if _, err := r.Environment(map[string]string{"ADMIN_PASSWORD": "isolated-dummy-password"}); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(r.Args, " ")
	if strings.Contains(args, "-Xmx8g") || !strings.Contains(args, "MaxRAMPercentage=60.0") || strings.Contains(args, "-nosteam") || strings.Contains(r.InstallScript(), "isolated-dummy-password") {
		t.Fatal("unsafe resource or credential default")
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "configure_project_zomboid") || !strings.Contains(launcher, "O_NOFOLLOW") {
		t.Fatal("bounded configuration handler missing")
	}
}

func TestProjectZomboidConfigurationBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux non-following descriptor boundary")
	}
	if output, err := exec.Command("python3", "-B", "-m", "unittest", "configuration.project_zomboid_test").CombinedOutput(); err != nil {
		t.Fatalf("Project Zomboid boundary: %v %s", err, output)
	}
}
