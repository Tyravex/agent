package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/games/hytale"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/minecraftproxy"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/steamcmd"
	"io"
	"regexp"
	"strings"
)

type ServiceGitProject struct {
	RecipeID         string                   `json:"recipeId,omitempty"`
	Proxy            *minecraftproxy.Settings `json:"proxy,omitempty"`
	Artifact         *software.Artifact       `json:"artifact,omitempty"`
	SoftwareArtifact *software.Artifact       `json:"softwareArtifact,omitempty"`
	AdvertisedIP     string                   `json:"advertisedIp,omitempty"`
	HostIP           string                   `json:"hostIp,omitempty"`
	AppID            int                      `json:"appId,omitempty"`
	Version          string                   `json:"version,omitempty"`
	URL              string                   `json:"url,omitempty"`
	SHA1             string                   `json:"sha1,omitempty"`
	Bytes            int64                    `json:"bytes,omitempty"`
	JavaMajor        int                      `json:"javaMajor,omitempty"`
	HostPort         int                      `json:"hostPort,omitempty"`
	EULAAccepted     bool                     `json:"eulaAccepted,omitempty"`
	Kind             string                   `json:"kind,omitempty"`
	BundleID         string                   `json:"bundleId,omitempty"`
	SHA256           string                   `json:"sha256,omitempty"`
	FileCount        int                      `json:"fileCount,omitempty"`
	TotalBytes       int64                    `json:"totalBytes,omitempty"`
	RepositoryURL    string                   `json:"repositoryUrl,omitempty"`
	Reference        string                   `json:"reference,omitempty"`
	Commit           string                   `json:"commit,omitempty"`
	Subdirectory     string                   `json:"subdirectory"`
}
type ServiceInstallPayloadV2 struct {
	FormatVersion int               `json:"formatVersion"`
	ServiceID     string            `json:"serviceId"`
	JobID         string            `json:"jobId"`
	NodeID        string            `json:"nodeId"`
	Egg           ServiceInstallEgg `json:"egg"`
	Runtime       struct {
		Image string `json:"image"`
	} `json:"runtime"`
	Resources  ServiceInstallResources  `json:"resources"`
	Catalog    ServiceInstallCatalog    `json:"catalog"`
	Project    ServiceGitProject        `json:"project"`
	DiskPolicy string                   `json:"diskPolicy"`
	Variables  []ServiceInstallVariable `json:"variables"`
	Network    []ServicePortBinding     `json:"network,omitempty"`
}
type ServiceInstallCommandV2 struct {
	CommandID  string                  `json:"commandId"`
	Operation  string                  `json:"operation"`
	ServiceID  string                  `json:"serviceId"`
	Parameters ServiceInstallPayloadV2 `json:"parameters"`
}

var publicGitProject = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+\.git$`)
var gitCommit = regexp.MustCompile(`^[a-f0-9]{40}$`)
var projectDirectory = regexp.MustCompile(`^(?:\.|[A-Za-z0-9_-]+(?:/[A-Za-z0-9_.-]+)*)$`)
var installKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
var installID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func DecodeServiceInstallCommandV2(data []byte) (ServiceInstallCommandV2, error) {
	return decodeServiceConfigurationCommand(data, false)
}
func DecodeServiceStartCommandV2(data []byte) (ServiceInstallCommandV2, error) {
	return decodeServiceConfigurationCommand(data, true)
}
func decodeServiceConfigurationCommand(data []byte, starting bool) (ServiceInstallCommandV2, error) {
	var command ServiceInstallCommandV2
	if len(data) > 16384 {
		return command, errors.New("installation command is too large")
	}
	if err := RejectDuplicateJSONKeys(data); err != nil {
		return command, errors.New("duplicate installation keys")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&command); err != nil {
		return ServiceInstallCommandV2{}, errors.New("invalid installation command v2")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ServiceInstallCommandV2{}, errors.New("trailing installation data")
	}
	if !ValidInstallCommandID(command.CommandID) || (!starting && command.Operation != ServiceInstallOperation || starting && command.Operation != "service.start" && command.Operation != "service.restart") || command.ServiceID != command.Parameters.ServiceID {
		return ServiceInstallCommandV2{}, errors.New("invalid installation identity")
	}
	if err := ValidateServiceInstallPayloadV2(command.Parameters); err != nil {
		return ServiceInstallCommandV2{}, err
	}
	return command, nil
}
func ValidateServiceInstallPayloadV2(value ServiceInstallPayloadV2) error {
	if value.FormatVersion != 2 || value.DiskPolicy != "MONITORED_STOP" || !installID.MatchString(value.ServiceID) || !installID.MatchString(value.JobID) || !installID.MatchString(value.NodeID) {
		return errors.New("invalid installation identity or disk policy")
	}
	if !validInstallString(value.Egg.ID, 128) || !validInstallString(value.Egg.Key, 128) || !validInstallString(value.Egg.Version, 64) {
		return errors.New("invalid Egg identity")
	}
	if !validInstallString(value.Runtime.Image, 255) || strings.ContainsAny(value.Runtime.Image, " \t\r\n") || strings.HasPrefix(value.Runtime.Image, "-") {
		return errors.New("invalid runtime image")
	}
	if value.Resources.MemoryMB < 128 || value.Resources.MemoryMB > 1048576 || value.Resources.CPUPercent < 1 || value.Resources.CPUPercent > 100 || value.Resources.DiskMB < 1 || value.Resources.DiskMB > 10485760 {
		return errors.New("invalid resource limits")
	}
	if err := ValidateServiceInstallCatalog(value.Catalog); err != nil {
		return err
	}
	if value.Project.AdvertisedIP != "" && (value.Project.Kind != "native-game" || value.Project.RecipeID != "impostor") {
		return errors.New("unexpected advertised game address")
	}
	if !ValidHostIP(value.Project.HostIP) || (value.Project.HostIP != "" && value.Project.Kind != "minecraft" && value.Project.Kind != "minecraft-proxy" && value.Project.Kind != "steam" && value.Project.Kind != "hytale" && value.Project.Kind != "native-game") {
		return errors.New("invalid project bind address")
	}
	if value.Project.Kind != "minecraft-proxy" && (value.Project.Proxy != nil || value.Project.Artifact != nil) {
		return errors.New("unexpected proxy fields")
	}
	if value.Project.Kind != "steam" && (value.Project.AppID != 0 || value.Catalog.Install.Mode == "steamcmd") {
		return errors.New("unexpected Steam fields")
	}
	if value.Project.Kind != "native-game" && (value.Project.RecipeID != "" || value.Catalog.Install.Mode == "native-archive") {
		return errors.New("unexpected native archive fields")
	}
	if value.Project.Kind == "native-game" {
		if err := validateNativeArchiveProject(value); err != nil {
			return err
		}
	} else if value.Project.Kind == "hytale" {
		p := value.Project
		if p.HostPort < 1024 || p.HostPort > 65535 || p.Subdirectory != "." || value.Runtime.Image != hytale.BaseImage || value.Egg.Key != "tyravex.hytale.vanilla" || value.Catalog.Install.Mode != "hytale" || value.Resources.MemoryMB < 4096 || value.Resources.DiskMB < 16384 ||
			p.AppID != 0 || p.SoftwareArtifact != nil || p.Version != "" || p.URL != "" || p.SHA1 != "" || p.Bytes != 0 || p.JavaMajor != 0 || p.EULAAccepted || p.RepositoryURL != "" || p.Reference != "" || p.Commit != "" || p.BundleID != "" || p.SHA256 != "" || p.FileCount != 0 || p.TotalBytes != 0 {
			return errors.New("invalid Hytale project")
		}
	} else if value.Catalog.Install.Mode == "hytale" {
		return errors.New("invalid Hytale project")
	} else if value.Project.Kind == "steam" {
		p := value.Project
		seven := p.AppID == 294420
		recipe, managed := steamgames.Lookup(value.Egg.Key)
		key, mode, memory, disk, lastPort := "tyravex.valheim.vanilla", "valheim", int64(4096), int64(10240), 65534
		if seven {
			key, mode, memory, disk, lastPort = "tyravex.sevendaystodie.vanilla", "7-days-to-die", 8192, 20480, 65532
		}
		firstPort := 1024
		if managed {
			firstPort = recipe.FirstPort()
			if !recipe.ValidProfile(value.Catalog.ProfileID) || p.AppID != recipe.AppID || value.Catalog.Startup.Entrypoint == nil || *value.Catalog.Startup.Entrypoint != recipe.Binary {
				return errors.New("native Steam recipe mismatch")
			}
			key, mode, memory, disk, lastPort = recipe.EggKey, "steam-game", recipe.MemoryMB, recipe.DiskMB, recipe.LastPort()
		}
		if (p.AppID != 896660 && !seven && !managed) || p.HostPort < firstPort || p.HostPort > lastPort || p.Subdirectory != "." || value.Egg.Key != key || value.Runtime.Image != steamcmd.BaseImage || value.Catalog.Install.Mode != "steamcmd" || value.Catalog.Startup.Mode != mode || value.Resources.MemoryMB < memory || value.Resources.DiskMB < disk ||
			p.SoftwareArtifact != nil || p.Version != "" || p.URL != "" || p.SHA1 != "" || p.Bytes != 0 || p.JavaMajor != 0 || p.EULAAccepted || p.RepositoryURL != "" || p.Reference != "" || p.Commit != "" || p.BundleID != "" || p.SHA256 != "" || p.FileCount != 0 || p.TotalBytes != 0 {
			return errors.New("invalid Valheim project")
		}
	} else if value.Project.Kind == "minecraft-proxy" {
		if err := ValidateMinecraftProxyProject(value); err != nil {
			return err
		}
	} else if value.Project.Kind == "minecraft" {
		if err := ValidateMinecraftProject(value); err != nil {
			return err
		}
	} else if value.Project.SoftwareArtifact != nil || value.Project.Version != "" || value.Project.URL != "" || value.Project.SHA1 != "" || value.Project.Bytes != 0 || value.Project.JavaMajor != 0 || value.Project.HostPort != 0 || value.Project.EULAAccepted || value.Catalog.Install.Mode == "minecraft" {
		return errors.New("unexpected Minecraft fields")
	} else if value.Project.Kind == "files" {
		if !ValidFilesDescriptor(value.Project) {
			return errors.New("invalid uploaded project descriptor")
		}
	} else {
		if value.Project.Kind != "" || value.Project.BundleID != "" || value.Project.SHA256 != "" || value.Project.FileCount != 0 || value.Project.TotalBytes != 0 {
			return errors.New("invalid Git project fields")
		}
		if !publicGitProject.MatchString(value.Project.RepositoryURL) || len(value.Project.RepositoryURL) > 255 || !gitCommit.MatchString(value.Project.Commit) || !validInstallString(value.Project.Reference, 100) || len(value.Project.Subdirectory) > 160 || !projectDirectory.MatchString(value.Project.Subdirectory) {
			return errors.New("invalid public Git project")
		}
		for _, part := range strings.Split(value.Project.Subdirectory, "/") {
			if part == ".." || part == ".git" {
				return errors.New("unsafe project subdirectory")
			}
		}
	}
	if err := ValidateServiceNetwork(value); err != nil {
		return err
	}
	if value.Variables == nil || len(value.Variables) > 64 {
		return errors.New("invalid variable declarations")
	}
	seen := make(map[string]bool)
	for _, variable := range value.Variables {
		if !installKey.MatchString(variable.Key) || seen[variable.Key] || variable.Description != nil {
			return errors.New("invalid variable declaration")
		}
		seen[variable.Key] = true
	}
	return nil
}
