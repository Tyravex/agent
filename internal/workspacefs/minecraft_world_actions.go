package workspacefs

import (
	"encoding/json"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"io/fs"
	"os"
	"path"
	"strings"
)

func copyMinecraftWorld(root *os.Root, source, target string, limit int64) (err error) {
	if e := check(root, source, false, false); e != nil {
		return e
	}
	if _, e := root.Lstat(target); !os.IsNotExist(e) {
		return errors.New("MC_WORLD_EXISTS")
	}
	size, e := mcWalk(root, source, nil)
	if e != nil {
		return e
	}
	if e = availableSpace(root, size, limit); e != nil {
		return e
	}
	if e = root.Mkdir(target, 0755); e != nil {
		return e
	}
	_ = root.Chown(target, 1000, 1000)
	complete := false
	defer func() {
		if !complete {
			_ = root.RemoveAll(target)
		}
	}()
	_, err = mcWalk(root, source, func(name string, info fs.FileInfo) error {
		relative := strings.TrimPrefix(name, source)
		dest := target + relative
		if name == source {
			return nil
		}
		if info.IsDir() {
			if e := root.Mkdir(dest, 0755); e != nil {
				return e
			}
			_ = root.Chown(dest, 1000, 1000)
			return nil
		}
		return copyTransferFile(root, root, name, dest, info)
	})
	if err != nil {
		return err
	}
	_ = root.Remove(path.Join(target, "uid.dat"))
	_ = root.Remove(path.Join(target, "session.lock"))
	complete = true
	return nil
}
func minecraftWorldAction(root *os.Root, req Request, input mc.Input) (map[string]any, error) {
	snapshot, e := minecraftWorlds(root)
	if e != nil {
		return nil, e
	}
	if input.Revision == "" || snapshot["revision"] != input.Revision {
		return nil, ErrConflict
	}
	worlds := snapshot["worlds"].([]minecraftWorld)
	var selected *minecraftWorld
	for _, world := range worlds {
		if world.Name == input.Name {
			copy := world
			selected = &copy
		}
	}
	switch req.Operation {
	case "minecraft.world.create":
		if !minecraftWorldName.MatchString(input.Name) || len(input.Seed) > 128 || strings.ContainsAny(input.Seed, "\x00\r\n") {
			return nil, errors.New("MC_WORLD_NAME_INVALID")
		}
		if _, e = root.Lstat(input.Name); !os.IsNotExist(e) {
			return nil, errors.New("MC_WORLD_EXISTS")
		}
		if input.Values["template"] != "" {
			return createMinecraftTemplate(root, req, input)
		}
		if _, err := minecraftGenerator(input.Values["generator"], ""); err != nil {
			return nil, err
		}
		if e = root.Mkdir(input.Name, 0755); e != nil {
			return nil, e
		}
		_ = root.Chown(input.Name, 1000, 1000)
		metadata, _ := json.Marshal(map[string]string{"seed": input.Seed, "generator": input.Values["generator"]})
		if e = mcAtomic(root, path.Join(input.Name, ".tyravex-world.json"), metadata); e != nil {
			_ = root.RemoveAll(input.Name)
			return nil, e
		}
		return map[string]any{"created": input.Name, "generationPending": true}, nil
	case "minecraft.world.import":
		source, e := clean(input.Source)
		if e != nil || !strings.HasPrefix(source, "imports/") || !minecraftWorldName.MatchString(input.Target) {
			return nil, ErrPath
		}
		if e = check(root, path.Join(source, "level.dat"), false, false); e != nil {
			return nil, errors.New("MC_WORLD_INVALID")
		}
		if e = copyMinecraftWorld(root, source, input.Target, req.MaxBytes); e != nil {
			return nil, e
		}
		return map[string]any{"imported": input.Target}, nil
	}
	if selected == nil {
		return nil, errors.New("MC_WORLD_NOT_FOUND")
	}
	switch req.Operation {
	case "minecraft.world.activate":
		changes := map[string]string{"level-name": selected.Name}
		if !selected.Generated {
			file, e := root.Open(path.Join(selected.Name, ".tyravex-world.json"))
			if e != nil {
				return nil, e
			}
			var metadata map[string]string
			e = json.NewDecoder(file).Decode(&metadata)
			file.Close()
			if e != nil || len(metadata["seed"]) > 128 {
				return nil, errors.New("MC_WORLD_INVALID")
			}
			changes["level-seed"] = metadata["seed"]
			_, props, err := mcProperties(root)
			if err != nil {
				return nil, err
			}
			generator, err := minecraftGenerator(metadata["generator"], props["level-type"])
			if err != nil {
				return nil, err
			}
			changes["level-type"] = generator
			changes["generator-settings"] = ""
		}
		data, _, e := mcProperties(root)
		if e != nil {
			return nil, e
		}
		input.Revision = mcHash(data)
		result, e := mcPatch(root, input, changes)
		if e != nil {
			return nil, e
		}
		result["world"] = selected.Name
		return result, nil
	case "minecraft.world.delete":
		if selected.Active {
			return nil, errors.New("MC_ACTIVE_WORLD")
		}
		for _, name := range mcWorldPaths(*selected) {
			if e = root.RemoveAll(name); e != nil {
				return nil, e
			}
		}
		return map[string]any{"deleted": selected.Name}, nil
	case "minecraft.world.clone":
		if !minecraftWorldName.MatchString(input.Target) {
			return nil, errors.New("MC_WORLD_NAME_INVALID")
		}
		created := []string{}
		for _, source := range mcWorldPaths(*selected) {
			target := input.Target + strings.TrimPrefix(source, selected.Name)
			if e = copyMinecraftWorld(root, source, target, req.MaxBytes); e != nil {
				for _, name := range created {
					_ = root.RemoveAll(name)
				}
				return nil, e
			}
			created = append(created, target)
		}
		return map[string]any{"cloned": input.Target}, nil
	case "minecraft.world.export":
		return exportMinecraftWorld(root, *selected, req.MaxBytes)
	}
	return nil, errors.New("MC_INVALID_REQUEST")
}
