package protocol

import (
	"github.com/Tyravex/agent/internal/workspacefs"
	"regexp"
)

const ServiceConsoleCapability = "service.console.input.v1"
const ServiceOperationsCapability = "service.operations.v1"
const ServiceSftpCapability = "service.sftp.v1"
const ServiceMinecraftExtensionManagementCapability = "service.minecraft.extensions.v2"
const ServiceMinecraftExtensionsCapability = "service.minecraft.extensions.v1"
const ServiceMetricsCapability = "service.metrics.v1"
const ServiceRuntimeReadsCapability = "service.runtime.reads.v2"
const ServiceSoftwareCapability = "service.software.v1"

var workspaceID = regexp.MustCompile(`^[a-f0-9-]{36}$`)

func ValidWorkspaceID(value string) bool { return workspaceID.MatchString(value) }

type WorkspaceRequest struct {
	RequestID string           `json:"requestId"`
	ServiceID string           `json:"serviceId"`
	NodeID    string           `json:"nodeId"`
	Operation string           `json:"operation"`
	Args      workspacefs.Args `json:"args"`
}
type WorkspaceResult struct {
	OK    bool           `json:"ok"`
	Data  map[string]any `json:"data,omitempty"`
	Error string         `json:"error,omitempty"`
}
