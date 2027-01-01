package steamgames

import (
	"strings"
	"testing"
)

func TestRenownCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.renown.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 1512690 || r.MemoryMB != 8192 || r.DiskMB != 16384 || r.StopSignal != "SIGINT" || r.StopTimeoutSeconds != 120 || r.StopCommand != "" || r.ConsoleInput || r.Terminal || len(r.Ports) != 2 || r.LastPort() != 65534 {
		t.Fatal("unexpected native contract")
	}
	for _, x := range []string{"configure_renown", "_managed_unreal_ini", "os.O_NOFOLLOW", "load_renown_vendor", "OnlineSubsystemRedpointEOS.EOSNetDriver"} {
		if !strings.Contains(LauncherFor(r), x) {
			t.Fatal(x)
		}
	}
	for _, x := range []string{"app_update 1512690 validate", "7f454c4602", ">\"$metadata\" 2>&1", "setup_renown_vendor", "trap - EXIT"} {
		if !strings.Contains(r.InstallScript(), x) {
			t.Fatal(x)
		}
	}
	for _, arg := range r.Args {
		if strings.Contains(arg, "QueryPort") || strings.Contains(arg, "ClientSecret") || strings.Contains(arg, "Password") {
			t.Fatal("unexpected public argument")
		}
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, vals := range map[string][]string{"SERVER_NAME": {"bad\nname", "-flags"}, "MAX_PLAYERS": {"0", "17"}, "MAX_TICK_RATE": {"19", "61"}, "JOIN_PASSWORD": {"short", "not=safe123456"}, "ADMIN_PASSWORD": {"default", "bad\npassword1234"}, "SAVE_NAME": {"../world", "AdminWhitelist", "PlayerTokens", "SaveGameMetaData", "PlayerFactionSaves"}, "PORT": {"32620"}} {
		for _, value := range vals {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
}
