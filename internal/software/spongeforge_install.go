package software

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"
)

const SpongeForgeManagedMod = "mods/.tyravex-spongeforge.jar"

// The second executable artifact is compiled into the agent, never accepted from an Egg URL.
func SpongeForgeArtifacts() (Artifact, Artifact) {
	var recipe struct {
		Artifact       Artifact `json:"artifact"`
		ForgeInstaller Artifact `json:"forgeInstaller"`
	}
	if json.Unmarshal(spongeForgeRecipeJSON, &recipe) != nil {
		return Artifact{}, Artifact{}
	}
	return recipe.Artifact, recipe.ForgeInstaller
}

func prepareSpongeForge(root *os.Root, artifact Artifact) error {
	if err := artifact.Validate(); err != nil {
		return err
	}
	// The unprivileged loader must be able to traverse its private parent stage.
	if err := os.Chown(root.Name(), 1000, 1000); err != nil {
		return err
	}
	const directory = ".tyravex-spongeforge-loader"
	if err := root.Mkdir(directory, 0700); err != nil {
		return err
	}
	if err := root.Chown(directory, 1000, 1000); err != nil {
		return err
	}
	loaderRoot, err := root.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer loaderRoot.Close()
	_, loader := SpongeForgeArtifacts()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	if _, err = Download(ctx, loaderRoot, loader); err != nil {
		return err
	}
	if err = Prepare(loaderRoot, loader); err != nil {
		// Keep the bounded installer diagnostics available to the existing log preservation path.
		_ = root.Rename(directory+"/installer.log", "installer.log")
		return err
	}
	_ = root.Rename(directory+"/installer.log", "installer.log")
	shim := "forge-" + loader.GameVersion + "-" + loader.Version + "-shim.jar"
	info, err := loaderRoot.Lstat(shim)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 32*1048576 {
		return errors.New("SOFTWARE_STAGE_INVALID")
	}
	for _, name := range []string{"libraries", shim} {
		if _, err = root.Lstat(name); !os.IsNotExist(err) {
			return errors.New("SOFTWARE_STAGE_INVALID")
		}
		if err = root.Rename(directory+"/"+name, name); err != nil {
			return err
		}
	}
	// Keep server.jar as the reviewed Sponge identity marker; Forge launches through its argument file.
	if err = root.Mkdir("mods", 0755); err != nil {
		return err
	}
	source, err := root.Open("server.jar")
	if err != nil {
		return err
	}
	defer source.Close()
	info, err = source.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != artifact.Bytes {
		return errors.New("SOFTWARE_STAGE_INVALID")
	}
	target, err := root.OpenFile(SpongeForgeManagedMod, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(target, sum), io.LimitReader(source, artifact.Bytes+1))
	if copyErr == nil {
		copyErr = target.Chown(1000, 1000)
	}
	if copyErr == nil {
		copyErr = target.Chmod(0644)
	}
	closeErr := target.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != artifact.Bytes || hex.EncodeToString(sum.Sum(nil)) != artifact.SHA256 {
		return errors.New("SOFTWARE_STAGE_INVALID")
	}
	if err = root.Chown("server.jar", 1000, 1000); err != nil {
		return err
	}
	if err = root.Chmod("server.jar", 0644); err != nil {
		return err
	}
	if err = root.Chown("mods", 1000, 1000); err != nil {
		return err
	}
	if err = root.Chmod(shim, 0644); err != nil {
		return err
	}
	return root.RemoveAll(directory)
}
