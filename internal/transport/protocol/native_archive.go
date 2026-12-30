package protocol

import (
	"errors"
	"github.com/Tyravex/agent/internal/games/nativearchive"
)

func validateNativeArchiveProject(value ServiceInstallPayloadV2) error {
	p := value.Project
	recipe, ok := nativearchive.Lookup(value.Egg.Key)
	if !ok || p.RecipeID != recipe.ID || p.HostPort < 1024 || p.HostPort > recipe.LastPort() || p.Subdirectory != "." || value.Runtime.Image != nativearchive.BaseImage || value.Catalog.Install.Mode != "native-archive" || value.Catalog.Startup.Mode != "native-game" || value.Catalog.Startup.Entrypoint == nil || *value.Catalog.Startup.Entrypoint != recipe.Binary || value.Resources.MemoryMB < recipe.MemoryMB || value.Resources.DiskMB < recipe.DiskMB ||
		p.AppID != 0 || p.SoftwareArtifact != nil || p.Version != "" || p.URL != "" || p.SHA1 != "" || p.Bytes != 0 || p.JavaMajor != 0 || p.EULAAccepted || p.RepositoryURL != "" || p.Reference != "" || p.Commit != "" || p.BundleID != "" || p.SHA256 != "" || p.FileCount != 0 || p.TotalBytes != 0 {
		return errors.New("invalid native archive project")
	}
	return nil
}
