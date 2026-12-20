package protocol

import (
	"errors"
)

func ValidateMinecraftProxyProject(value ServiceInstallPayloadV2) error {
	p := value.Project
	if p.Proxy == nil || p.Artifact == nil || p.Proxy.Validate() != nil || p.Artifact.Validate() != nil || p.Artifact.Engine != p.Proxy.Engine || value.Egg.Key != "tyravex.minecraft.proxy."+p.Proxy.Engine || p.JavaMajor != 25 || p.HostPort < 1024 || p.HostPort > 65535 || p.Subdirectory != "." || value.Catalog.Install.Mode != "minecraft-proxy" || value.Catalog.RuntimeVersion == nil || *value.Catalog.RuntimeVersion != "25" || p.SoftwareArtifact != nil || p.EULAAccepted || p.Version != "" || p.URL != "" || p.SHA1 != "" || p.Bytes != 0 || p.AppID != 0 || p.RepositoryURL != "" || p.Commit != "" || p.Reference != "" || p.BundleID != "" || p.SHA256 != "" || p.FileCount != 0 || p.TotalBytes != 0 || value.Network != nil {
		return errors.New("PROXY_PROJECT_INVALID")
	}
	return nil
}
