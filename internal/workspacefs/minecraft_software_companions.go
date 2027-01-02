package workspacefs

import (
	"encoding/json"
	"github.com/Tyravex/agent/internal/software"
	"io"
	"os"
	"path"
)

const stagedMinecraftRecipe = ".tyravex-recipe.json"

// Some current Forge releases put a small launcher shim beside libraries.
// Its name is derived from the verified recipe, never from an arbitrary path in a JAR.
func stageMinecraftRecipe(root *os.Root, artifact *software.Artifact) error {
	if artifact == nil {
		return nil
	}
	body, err := json.Marshal(artifact)
	if err != nil {
		return err
	}
	file, err := root.OpenFile(stagedMinecraftRecipe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(body)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func publishMinecraftCompanions(root *os.Root, stageID string) error {
	directory := path.Join(".tyravex-software", stageID)
	recipe, err := root.Open(path.Join(directory, stagedMinecraftRecipe))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(recipe, 16385))
	recipe.Close()
	if err != nil || len(body) > 16384 {
		return ErrPath
	}
	var artifact software.Artifact
	if json.Unmarshal(body, &artifact) != nil || artifact.Validate() != nil {
		return ErrPath
	}
	if err = publishSpongeForgeCompanion(root, directory, artifact); err != nil {
		return err
	}
	if artifact.Engine == "quilt" {
		return publishQuiltCompanion(root, directory)
	}
	if artifact.Engine != "forge" && artifact.Engine != "spongeforge" {
		return nil
	}
	loaderVersion := artifact.Version
	if artifact.Engine == "spongeforge" {
		loaderVersion = artifact.Loader
	}
	name := "forge-" + artifact.GameVersion + "-" + loaderVersion + "-shim.jar"
	source := path.Join(directory, name)
	info, err := root.Lstat(source)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 512*1048576 {
		return ErrPath
	}
	if err = check(root, name, true, true); err != nil {
		return err
	}
	if old, err := root.Lstat(name); err == nil && !old.Mode().IsRegular() {
		return ErrPath
	}
	return root.Rename(source, name)
}
