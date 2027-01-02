package workspacefs

import (
	"archive/zip"
	"os"
	"strings"
)

// Inspect bounded JAR metadata without hashing a large server artifact for each catalog read.
func minecraftExtensionEngine(root *os.Root) string {
	if check(root, "server.jar", false, false) != nil {
		return "custom"
	}
	file, err := root.Open("server.jar")
	if err != nil {
		return "custom"
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 512*1048576 {
		return "custom"
	}
	archive, err := zip.NewReader(&limitedMetadataReader{file: file, remaining: 4 * 1048576}, info.Size())
	if err != nil || len(archive.File) > 20000 {
		return "custom"
	}
	return minecraftArchiveEngine(archive)
}

// Software identity and extension policy share precedence across mixed loader namespaces.
func minecraftArchiveEngine(archive *zip.Reader) string {
	for _, file := range archive.File {
		if file.Name == "io/izzel/arclight/server/Launcher.class" {
			return "arclight"
		}
	}
	// Sponge bundles bootstrap namespaces that must not be mistaken for Forge/Bukkit.
	for _, entry := range archive.File {
		if entry.Name == "org/spongepowered/vanilla/installer/InstallerMain.class" {
			return "spongevanilla"
		}
	}
	for _, entry := range archive.File {
		if entry.Name == "org/spongepowered/forge/applaunch/transformation/ForgeTransformationService.class" {
			return "spongeforge"
		}
	}
	if isQuiltLauncher(archive) {
		return "quilt"
	}
	// Canvas carries its own API and must take precedence over shared Paperclip/Folia markers.
	for _, entry := range archive.File {
		if strings.HasPrefix(entry.Name, "META-INF/libraries/io/canvasmc/canvas/canvas-api/") && strings.HasSuffix(entry.Name, ".jar") {
			return "canvas"
		}
	}
	// Official Folia bundles its distinct API while sharing the Paperclip bootstrap.
	for _, entry := range archive.File {
		if strings.HasPrefix(entry.Name, "META-INF/libraries/dev/folia/folia-api/") && strings.HasSuffix(entry.Name, ".jar") {
			return "folia"
		}
	}
	markers := map[string]bool{}
	for _, entry := range archive.File {
		name := strings.ToLower(entry.Name)
		for _, marker := range []string{"com/velocitypowered/proxy/velocityserver.class", "net/md_5/bungee/bungeecord.class", "net/md_5/bungee/bootstrap.class", "net/fabricmc/", "net/neoforged/", "net/minecraftforge/", "purpur", "paperclip", "papermc", "org/bukkit/", "org/spigotmc/", "net/minecraft/server/", "net/minecraft/bundler/"} {
			if strings.Contains(name, marker) {
				markers[marker] = true
			}
		}
	}
	for _, row := range []struct {
		engine  string
		markers []string
	}{
		{"velocity", []string{"com/velocitypowered/proxy/velocityserver.class"}}, {"bungeecord", []string{"net/md_5/bungee/bungeecord.class", "net/md_5/bungee/bootstrap.class"}}, {"fabric", []string{"net/fabricmc/"}}, {"neoforge", []string{"net/neoforged/"}}, {"forge", []string{"net/minecraftforge/"}},
		{"purpur", []string{"purpur"}}, {"paper", []string{"paperclip", "papermc"}}, {"spigot", []string{"org/bukkit/", "org/spigotmc/"}},
		{"vanilla", []string{"net/minecraft/server/", "net/minecraft/bundler/"}},
	} {
		for _, marker := range row.markers {
			if markers[marker] {
				return row.engine
			}
		}
	}
	return "custom"
}

func extensionKindForEngine(engine string) string {
	switch engine {
	case "paper", "spigot", "purpur", "velocity", "bungeecord":
		return "plugin"
	case "fabric", "forge", "neoforge", "quilt":
		return "mod"
	}
	return ""
}
