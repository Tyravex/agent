package protocol

import (
	"errors"
	"github.com/Tyravex/agent/internal/minecraft"
	"strconv"
)

func ValidateMinecraftProject(value ServiceInstallPayloadV2) error {
	project := value.Project
	artifact := minecraft.Artifact{Version: project.Version, URL: project.URL, SHA1: project.SHA1, Bytes: project.Bytes, JavaMajor: project.JavaMajor}
	if err := artifact.Validate(); err != nil {
		return err
	}
	if project.Kind != "minecraft" || project.Subdirectory != "." || !project.EULAAccepted || project.HostPort < 1024 || project.HostPort > 65535 ||
		project.RepositoryURL != "" || project.Reference != "" || project.Commit != "" || project.BundleID != "" || project.SHA256 != "" || project.FileCount != 0 || project.TotalBytes != 0 ||
		value.Catalog.Install.Mode != "minecraft" || value.Catalog.RuntimeVersion == nil || *value.Catalog.RuntimeVersion != strconv.Itoa(project.JavaMajor) {
		return errors.New("invalid Minecraft project or allocation")
	}
	if value.Catalog.ProfileID != nil && (project.SoftwareArtifact == nil || project.SoftwareArtifact.Engine != "arclight" || *value.Catalog.ProfileID != project.SoftwareArtifact.Loader) {
		return errors.New("invalid Minecraft loader profile")
	}
	if project.SoftwareArtifact != nil {
		if project.SoftwareArtifact.Engine == "arclight" && (value.Egg.Key != "tyravex.minecraft.java.arclight" || project.JavaMajor != 21 || value.Resources.MemoryMB < 4096 || value.Catalog.ProfileID == nil) {
			return errors.New("invalid Arclight Java, profile or resource allocation")
		}
		if project.SoftwareArtifact.Engine == "spongeforge" && (value.Egg.Key != "tyravex.minecraft.java.spongeforge" || project.JavaMajor != 25 || value.Resources.MemoryMB < 4096) {
			return errors.New("invalid SpongeForge Java, Egg or resource allocation")
		}
		if project.SoftwareArtifact.Engine == "spongevanilla" && (value.Egg.Key != "tyravex.minecraft.java.spongevanilla" || project.JavaMajor != 25 || value.Resources.MemoryMB < 2048) {
			return errors.New("invalid SpongeVanilla Java, Egg or resource allocation")
		}
		if project.SoftwareArtifact.Engine == "canvas" && (project.JavaMajor < 25 || value.Resources.MemoryMB < 4096) {
			return errors.New("invalid Canvas Java or resource allocation")
		}
		if project.SoftwareArtifact.Validate() != nil || project.SoftwareArtifact.GameVersion != "" && project.SoftwareArtifact.GameVersion != project.Version {
			return errors.New("invalid Minecraft software recipe")
		}
	}
	return nil
}
