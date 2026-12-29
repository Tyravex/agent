package sevendaystodie

import "testing"

func TestValidationRejectsUnsafeBranchesPathsAndPlayerCounts(t *testing.T) {
	values := map[string]string{"SDTD_SERVER_NAME": "Friends <&>", "SDTD_GAME_NAME": "friends", "SDTD_WORLD": "Navezgane", "SDTD_MAX_PLAYERS": "8", "SDTD_BRANCH": "public"}
	if err := ValidateEnvironment(values); err != nil {
		t.Fatal(err)
	}
	for key, bad := range map[string]string{"SDTD_PLATFORM": "none -inject", "SDTD_GAME_NAME": "../world", "SDTD_WORLD": "../../world", "SDTD_BRANCH": "public +quit", "SDTD_MAX_PLAYERS": "65", "SDTD_PASSWORD": "password\nINJECT=x"} {
		original := values[key]
		values[key] = bad
		if ValidateEnvironment(values) == nil {
			t.Fatalf("accepted %s", key)
		}
		values[key] = original
	}
}
