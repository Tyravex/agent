package software

import (
	_ "embed"
	"encoding/json"
	"errors"
)

//go:embed recipes/spongevanilla.json
var spongeVanillaRecipeJSON []byte

// Validate the full accepted recipe, including identity, length and digest.
func validateSpongeVanillaArtifact(value Artifact) error {
	var recipe struct {
		Artifact Artifact `json:"artifact"`
	}
	if json.Unmarshal(spongeVanillaRecipeJSON, &recipe) != nil || value != recipe.Artifact {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	return nil
}
