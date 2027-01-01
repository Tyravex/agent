package protocol

import "testing"

func TestHoldfastDescriptorAllowsOnlyReviewedSpaceContainingSteamBinary(t *testing.T) {
	profile := "frontlines"
	entry := "Holdfast NaW"
	value := ServiceInstallCatalog{WorkingDirectory: "/app", Install: ServiceCatalogInstall{Mode: "steamcmd", PackageManager: "none"}, Startup: ServiceCatalogStartup{Mode: "steam-game", Entrypoint: &entry}, ProfileID: &profile}
	if err := ValidateServiceInstallCatalog(value); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Holdfast NaW ", " Holdfast NaW", "Holdfast Other", "Holdfast NaW;id", "Holdfast NaW\n", "../Holdfast NaW", "/Holdfast NaW"} {
		entry = name
		if ValidateServiceInstallCatalog(value) == nil {
			t.Fatalf("accepted unreviewed spaced entrypoint %q", name)
		}
	}
	entry = "Holdfast NaW"
	value.Install.Mode = "native-archive"
	value.Startup.Mode = "native-game"
	value.ProfileID = nil
	if ValidateServiceInstallCatalog(value) == nil {
		t.Fatal("Steam exception leaked into archive entrypoints")
	}
}
