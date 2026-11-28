package protocol

import "errors"

// InstallationFailure is a public code, never raw tool output or environment data.
type InstallationFailure string

func (f InstallationFailure) Error() string { return string(f) }

const (
	InstallConfigurationChanged   InstallationFailure = "SERVICE_INSTALL_CONFIGURATION_CHANGED"
	InstallReconciliationRequired InstallationFailure = "SERVICE_INSTALL_RECONCILIATION_REQUIRED"
	InstallVolumeNotEmpty         InstallationFailure = "SERVICE_INSTALL_VOLUME_NOT_EMPTY"
	InstallOwnershipMismatch      InstallationFailure = "SERVICE_INSTALL_OWNERSHIP_MISMATCH"
	InstallImageUnavailable       InstallationFailure = "SERVICE_INSTALL_IMAGE_UNAVAILABLE"
	InstallPreparationFailed      InstallationFailure = "SERVICE_INSTALL_PREPARATION_FAILED"
	InstallDownloadFailed         InstallationFailure = "SERVICE_INSTALL_DOWNLOAD_FAILED"
	InstallRuntimeFailed          InstallationFailure = "SERVICE_INSTALL_RUNTIME_FAILED"
	InstallHelperUnavailable      InstallationFailure = "SERVICE_INSTALL_HELPER_UNAVAILABLE"
	InstallDockerUnavailable      InstallationFailure = "SERVICE_INSTALL_DOCKER_UNAVAILABLE"
)

func InstallationFailureCode(err error) string {
	var failure InstallationFailure
	if errors.As(err, &failure) {
		switch failure {
		case InstallConfigurationChanged, InstallReconciliationRequired, InstallVolumeNotEmpty,
			InstallOwnershipMismatch, InstallImageUnavailable, InstallPreparationFailed,
			InstallDownloadFailed, InstallRuntimeFailed, InstallHelperUnavailable, InstallDockerUnavailable:
			return string(failure)
		}
	}
	return "SERVICE_INSTALL_FAILED"
}
