package installation

import (
	"encoding/json"
	"github.com/Tyravex/agent/internal/transport/protocol"
)

// sameRecipeExceptEggRevision ignores descriptor identity and the operation ID only.
// Callers retain their own explicit policies for source files, variables and bindings.
func sameRecipeExceptEggRevision(expected, actual protocol.ServiceInstallPayloadV2) bool {
	if expected.Egg.Key != actual.Egg.Key {
		return false
	}
	expected.Egg.ID, actual.Egg.ID = "", ""
	expected.Egg.Version, actual.Egg.Version = "", ""
	expected.JobID, actual.JobID = "", ""
	left, leftErr := json.Marshal(expected)
	right, rightErr := json.Marshal(actual)
	return leftErr == nil && rightErr == nil && string(left) == string(right)
}
