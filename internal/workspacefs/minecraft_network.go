package workspacefs

import (
	"bytes"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"os"
	"strings"
)

func managedProperties(req Request, name string) bool {
	return req.ManagedMinecraft && strings.EqualFold(name, "server.properties")
}

func minecraftControls(root *os.Root) (map[string]string, error) {
	if err := check(root, "server.properties", true, false); err != nil {
		return nil, err
	}
	data, err := smallMinecraftFile(root, "server.properties")
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		if err.Error() == "MINECRAFT_CONFIG_INVALID" {
			return map[string]string{}, nil
		}
		return nil, err
	}
	values, err := mc.Parse(data)
	if err != nil {
		// Replacing a broken file must remain possible; private controls default off.
		return map[string]string{}, nil
	}
	return values, nil
}

func normalizeMinecraftInput(root *os.Root, data []byte) ([]byte, error) {
	controls, err := minecraftControls(root)
	if err != nil {
		return nil, err
	}
	return mc.NormalizeNetwork(data, controls)
}

func prepareMinecraftNetwork(root *os.Root) (map[string]any, error) {
	if err := check(root, "server.properties", true, false); err != nil {
		return nil, err
	}
	data, err := smallMinecraftFile(root, "server.properties")
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	// A real start keeps the explicit control setting; ordinary file writes use
	// the existing setting instead of trusting replacement file contents.
	next, err := mc.NormalizeNetwork(data, nil)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(data, next) {
		if err = mcAtomic(root, "server.properties", next); err != nil {
			return nil, err
		}
	}
	return minecraftPreflight(root, false), nil
}

// Normalize a staged copy before exposing it at the managed destination.
func normalizeMinecraftTransfer(root *os.Root, req Request, stage, target string) error {
	if !managedProperties(req, target) {
		return nil
	}
	if err := check(root, stage, false, false); err != nil {
		return err
	}
	data, err := smallMinecraftFile(root, stage)
	if err != nil {
		return err
	}
	next, err := normalizeMinecraftInput(root, data)
	if err != nil {
		return err
	}
	return mcAtomic(root, stage, next)
}

func renameMinecraftProperties(root *os.Root, req Request, name string) (map[string]any, error) {
	result, err := runCopy(root, req, name)
	if err != nil {
		return nil, err
	}
	info, err := root.Lstat(name)
	if err != nil || revision(info) != req.Args.ExpectedRevision {
		return nil, ErrConflict
	}
	if err = root.Remove(name); err != nil {
		return nil, err
	}
	return result, nil
}

func normalizeMinecraftWrite(root *os.Root, req Request, name string, content []byte) ([]byte, error) {
	if !managedProperties(req, name) {
		return content, nil
	}
	return normalizeMinecraftInput(root, content)
}

func minecraftManagedPathError(req Request, name string) error {
	if req.ManagedMinecraft && req.Operation == "files.extract" {
		target, err := clean(req.Args.Target)
		if err != nil {
			return err
		}
		if managedProperties(req, target) {
			return errors.New("MC_PROPERTY_MANAGED")
		}
	}
	if managedProperties(req, name) && (req.Operation == "files.remove" || req.Operation == "files.rename" || req.Operation == "files.mkdir") {
		return errors.New("MC_PROPERTY_MANAGED")
	}
	return nil
}
