package software

import "testing"

func TestMinecraftEngineRecipes(t *testing.T) {
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	recipes := []Artifact{
		{Engine: "purpur", Version: "2329", GameVersion: "1.21.1", URL: "https://api.purpurmc.org/v2/purpur/1.21.1/2329/download", SHA256: hash, Bytes: 1234},
		{Engine: "forge", Version: "52.1.0", GameVersion: "1.21.1", URL: "https://maven.minecraftforge.net/net/minecraftforge/forge/1.21.1-52.1.0/forge-1.21.1-52.1.0-installer.jar", SHA256: hash, Bytes: 1234},
		{Engine: "neoforge", Version: "26.3.0.119", GameVersion: "26.3", URL: "https://maven.neoforged.net/releases/net/neoforged/neoforge/26.3.0.119/neoforge-26.3.0.119-installer.jar", SHA256: hash, Bytes: 1234},
		{Engine: "spigot", Version: "b203", GameVersion: "1.21.1", URL: "https://github.com/SpigotMC/BuildTools/releases/download/build/b203/BuildTools.jar", SHA256: hash, Bytes: 1234},
	}
	for _, recipe := range recipes {
		t.Run(recipe.Engine, func(t *testing.T) {
			if err := recipe.Validate(); err != nil {
				t.Fatal(err)
			}
			invalid := recipe
			invalid.URL = "https://127.0.0.1/installer.jar"
			if invalid.Validate() == nil {
				t.Fatal("accepted substituted origin")
			}
			invalid = recipe
			invalid.SHA256 = ""
			if invalid.Validate() == nil {
				t.Fatal("accepted unpinned installer")
			}
			invalid = recipe
			invalid.Bytes = -1
			if invalid.Validate() == nil {
				t.Fatal("accepted invalid byte count")
			}
		})
	}
	if recipes[1].ArgumentsFile() != "libraries/net/minecraftforge/forge/1.21.1-52.1.0/unix_args.txt" {
		t.Fatal("Forge launcher path")
	}
	if recipes[2].ArgumentsFile() != "libraries/net/neoforged/neoforge/26.3.0.119/unix_args.txt" {
		t.Fatal("NeoForge launcher path")
	}
	if recipes[3].ArgumentsFile() != "" {
		t.Fatal("Spigot must launch the compiled server.jar")
	}
}
