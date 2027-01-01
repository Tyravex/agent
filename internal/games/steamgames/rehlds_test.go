package steamgames

import (
	"context"
	rehldsRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/rehlds"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReHLDSReviewedProfiles(t *testing.T) {
	r, ok := Lookup("tyravex.counterstrike16.vanilla")
	if !ok {
		t.Fatal("CS 1.6 recipe missing")
	}
	profile := "rehlds"
	script, err := r.InstallScriptForProfile(&profile)
	if err != nil || !strings.Contains(script, "REHLDS_FRESH_INSTALL_REQUIRED") || strings.Contains(script, "+app_update") {
		t.Fatal("ReHLDS must use the bounded compiled installer")
	}
	for _, id := range []string{"vanilla", ""} {
		var p *string
		if id != "" {
			p = &id
		}
		script, err := r.InstallScriptForProfile(p)
		if err != nil || strings.Count(script, "+app_update 90 validate") != 3 || !strings.Contains(script, "STEAM_GAME_PROFILE_REINSTALL_REQUIRED") {
			t.Fatal("Vanilla default changed or reverse guard absent")
		}
	}
	for _, id := range []string{"../rehlds", "rehlds;quit", "steam_legacy"} {
		if _, err := r.InstallScriptForProfile(&id); err == nil {
			t.Fatal("unreviewed profile accepted")
		}
	}
	if capabilities := ProfileCapabilities(r); len(capabilities) != 1 || capabilities[0] != ReHLDSCapability {
		t.Fatal("explicit profile capability absent")
	}
	r.Profiles = r.Profiles[:1]
	if UsesReHLDS(r, &profile) || len(ProfileCapabilities(r)) != 0 {
		t.Fatal("old definition falsely advertises ReHLDS")
	}
}
func TestReHLDSInstallationBoundariesLinux(t *testing.T) {
	if os.Getenv("TYRAVEX_REHLDS_BOUNDARY_TESTS") != "1" {
		t.Skip("explicit isolated Docker boundary opt-in required")
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "install.py"), []byte(rehldsRuntime.Installer), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("test/rehlds_test.py")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "test.py"), source, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull", "never", "--network", "none", "--memory", "256m", "--user", "1000:1000", "--cap-drop", "ALL", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=128m", "--mount", "type=bind,source="+directory+",target=/test,readonly", "--entrypoint", "python3", RuntimeImage, "-B", "/test/test.py").CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Ran 12 tests") || !strings.Contains(string(output), "OK") {
		t.Fatal("ReHLDS boundary regression", err, string(output))
	}
	t.Log("REHLDS_INSTALLATION_BOUNDARIES_12_PASS")
}
