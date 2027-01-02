package software

import (
	"errors"
	"fmt"
	"regexp"
)

// Every new recipe names an official, versioned artifact and carries an immutable digest.
func (a Artifact) validateAdditionalEngine() error {
	valid := regexp.MustCompile(`^[A-Za-z0-9_.+\-]{1,80}$`)
	if !valid.MatchString(a.GameVersion) || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(a.SHA256) || a.Bytes < 1 || a.Bytes > 512*1048576 {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	expected := ""
	switch a.Engine {
	case "quilt":
		if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(a.Installer) || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(a.Version) || a.Loader != a.Version || a.Bytes > 32*1048576 {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		expected = fmt.Sprintf("https://maven.quiltmc.org/repository/release/org/quiltmc/quilt-installer/%s/quilt-installer-%s.jar", a.Installer, a.Installer)
	case "arclight":
		return validateArclightArtifact(a)
	case "spongeforge":
		return validateSpongeForgeArtifact(a)
	case "spongevanilla":
		return validateSpongeVanillaArtifact(a)
	case "canvas":
		if !regexp.MustCompile(`^26\.[1-9]\d*(?:\.\d+)?$`).MatchString(a.GameVersion) || !regexp.MustCompile(`^[1-9]\d{0,8}$`).MatchString(a.Version) {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		expected = fmt.Sprintf("https://jenkins.canvasmc.io/job/Canvas/%s/artifact/canvas-server/build/libs/canvas-build.%s.jar", a.Version, a.Version)
	case "purpur":
		if !regexp.MustCompile(`^\d+$`).MatchString(a.Version) {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		expected = fmt.Sprintf("https://api.purpurmc.org/v2/purpur/%s/%s/download", a.GameVersion, a.Version)
	case "forge":
		expected = fmt.Sprintf("https://maven.minecraftforge.net/net/minecraftforge/forge/%s-%s/forge-%s-%s-installer.jar", a.GameVersion, a.Version, a.GameVersion, a.Version)
	case "neoforge":
		if !regexp.MustCompile(`^\d+\.\d+\.\d+(?:\.\d+)?$`).MatchString(a.Version) {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		expected = fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", a.Version, a.Version)
	case "spigot":
		if !regexp.MustCompile(`^b\d+$`).MatchString(a.Version) {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		expected = fmt.Sprintf("https://github.com/SpigotMC/BuildTools/releases/download/build/%s/BuildTools.jar", a.Version)
	default:
		return errors.New("SOFTWARE_ENGINE_UNSUPPORTED")
	}
	if a.URL != expected {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	return nil
}

func (a Artifact) ArgumentsFile() string {
	switch a.Engine {
	case "spongeforge":
		return fmt.Sprintf("libraries/net/minecraftforge/forge/%s-%s/unix_args.txt", a.GameVersion, a.Loader)
	case "forge":
		return fmt.Sprintf("libraries/net/minecraftforge/forge/%s-%s/unix_args.txt", a.GameVersion, a.Version)
	case "neoforge":
		return fmt.Sprintf("libraries/net/neoforged/neoforge/%s/unix_args.txt", a.Version)
	}
	return ""
}
