package protocol

import (
	"errors"
	"fmt"
	"testing"
)

func TestInstallationFailureCodesNeverExposeArbitraryToolErrors(t *testing.T) {
	if code := InstallationFailureCode(fmt.Errorf("step failed: %w", InstallVolumeNotEmpty)); code != "SERVICE_INSTALL_VOLUME_NOT_EMPTY" {
		t.Fatal(code)
	}
	for _, err := range []error{errors.New("password=private"), InstallationFailure("TOKEN=private"), nil} {
		if code := InstallationFailureCode(err); code != "SERVICE_INSTALL_FAILED" {
			t.Fatal("private error exposed", code)
		}
	}
}
