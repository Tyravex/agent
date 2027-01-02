package software

import (
	_ "embed"
	"encoding/json"
	"errors"
)

//go:embed recipes/spongeforge.json
var spongeForgeRecipeJSON []byte

// Validate the full accepted recipe, including identity, length and digest.
func validateSpongeForgeArtifact(value Artifact) error {
	var recipe struct {
		Artifact Artifact `json:"artifact"`
	}
	if json.Unmarshal(spongeForgeRecipeJSON, &recipe) != nil || value != recipe.Artifact {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	return nil
}
