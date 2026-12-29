package hytale

import "testing"

func TestAuthorizationAndChannelAreRequired(t *testing.T) {
	for _, mode := range []string{"release", "pre-release"} {
		if err := ValidateEnvironment(map[string]string{"HYTALE_PATCHLINE": mode, "HYTALE_DOWNLOAD_CREDENTIALS": "private"}, true); err != nil {
			t.Fatal(err)
		}
	}
	if ValidateEnvironment(map[string]string{"HYTALE_PATCHLINE": "release"}, true) == nil {
		t.Fatal("download without authorization")
	}
	if ValidateEnvironment(map[string]string{"HYTALE_PATCHLINE": "release", "HYTALE_SERVER_SESSION_TOKEN": "s"}, false) == nil {
		t.Fatal("runtime without identity token")
	}
	if ValidateEnvironment(map[string]string{"HYTALE_PATCHLINE": "arbitrary"}, true) == nil {
		t.Fatal("unsupported channel")
	}
}
