package steamgames

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHumanitzCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.humanitz.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 2728330 || r.InstallBranch != "linuxbranch" || r.MemoryMB != 6144 || r.DiskMB != 4096 || r.StopSignal != "SIGINT" || r.StopTimeoutSeconds != 120 || r.StopCommand != "" || r.ConsoleInput || len(r.Ports) != 2 || r.LastPort() != 65534 {
		t.Fatal("unexpected contract")
	}
	for _, x := range []string{"configure_humanitz", "_managed_unreal_ini", "os.O_NOFOLLOW", "REF_GameServerSettings.ini"} {
		if !strings.Contains(LauncherFor(r), x) {
			t.Fatal(x)
		}
	}
	if !strings.Contains(r.InstallScript(), "+app_update 2728330 -beta linuxbranch validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("missing reviewed branch or native verification")
	}
	for _, argument := range r.Args {
		if strings.Contains(argument, "env:SERVER_NAME") {
			t.Fatal("display name must stay outside Unreal argv")
		}
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, vals := range map[string][]string{"SERVER_NAME": {"bad\nname", "-flags"}, "MAX_PLAYERS": {"0", "17"}, "MAX_TICK_RATE": {"19", "61"}, "JOIN_PASSWORD": {"short", "bad=secret12345"}, "ADMIN_PASSWORD": {"short"}, "SAVE_NAME": {"../world", "bad.world", "bad/world"}, "SERVER_MODE": {"other"}, "PORT": {"32630"}, "BRANCH": {"public"}} {
		for _, value := range vals {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
	for _, invalid := range []Recipe{{ID: "humanitz", AppID: 2728330, InstallBranch: "public"}, {ID: "other", AppID: 2728330, InstallBranch: "linuxbranch"}, {ID: "humanitz", AppID: 1, InstallBranch: "linuxbranch"}, {ID: "humanitz", AppID: 2728330, InstallBranch: "linuxbranch;quit"}} {
		if validCompiledInstallBranch(invalid) {
			t.Fatal("unreviewed branch accepted")
		}
	}
}

// These parser and real-child-process tests also run in Linux CI, not only local Docker acceptance.
func TestPrivateUnrealLinuxPythonBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux descriptor and signal semantics")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("Python 3 is required for native configuration boundaries")
	}
	args := []string{"-B", "-m", "unittest", "steamgames.configuration.test.renown_test", "steamgames.configuration.test.renown_vendor_test", "steamgames.configuration.test.renown_supervisor_test", "steamgames.configuration.test.humanitz_test", "steamgames.configuration.test.plains_of_pain_test", "steamgames.configuration.test.rising_world_test", "steamgames.configuration.test.holdfast_test", "steamgames.configuration.test.satisfactory_test", "-v"}
	command := exec.Command(python, args...)
	command.Dir = filepath.Join("..")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Linux private configuration boundaries failed: %v\n%s", err, output)
	}
}
