package workspacefs

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	mc "github.com/Tyravex/agent/internal/minecraft/tools"
)

type minecraftWorldTemplate struct {
	ID             string   `json:"id"`
	Version        string   `json:"version"`
	Kind           string   `json:"kind"`
	Available      bool     `json:"available"`
	Source         string   `json:"source,omitempty"`
	Engines        []string `json:"engines,omitempty"`
	Reason         string   `json:"reason,omitempty"`
	MinGameVersion string   `json:"minGameVersion,omitempty"`
}

// Templates are real imported worlds. A catalog entry alone never creates a world.
func minecraftWorldTemplates(root *os.Root) ([]minecraftWorldTemplate, []byte) {
	items := []minecraftWorldTemplate{
		{ID: "skyblock", Version: "1.0.0", Kind: "map", MinGameVersion: "1.21.1", Reason: "MC_TEMPLATE_VERSION_UNVERIFIED"},
		{ID: "oneblock", Version: "1", Kind: "plugin-mode", Engines: []string{"paper", "spigot", "purpur"}, Reason: "MC_TEMPLATE_PLUGIN_REQUIRED"},
		{ID: "bskyblock", Version: "1", Kind: "plugin-mode", Engines: []string{"paper", "spigot", "purpur"}, Reason: "MC_TEMPLATE_PLUGIN_REQUIRED"},
	}
	fingerprints := []byte{}
	for index := range items {
		item := &items[index]
		if item.Kind != "map" {
			continue
		}
		if item.ID == "skyblock" {
			version := minecraftTemplateGameVersion(root)
			item.Available = minecraftAtLeast1211(version)
			if item.Available {
				item.Reason = ""
			}
			fingerprints = append(fingerprints, []byte(version+mc.SkyblockTemplateSHA256)...)
			continue
		}
		name := path.Join(item.Source, "level.dat")
		if check(root, name, false, false) != nil {
			continue
		}
		data, err := smallMinecraftFile(root, name)
		if err != nil || len(data) < 3 || data[0] != 0x1f || data[1] != 0x8b {
			continue
		}
		item.Available, item.Reason = true, ""
		fingerprints = append(fingerprints, []byte(mcHash(data))...)
	}
	encoded, _ := json.Marshal(items)
	return items, append(encoded, fingerprints...)
}

func minecraftGenerator(value, existing string) (string, error) {
	if value == "" {
		value = "default"
	}
	legacy := map[string]string{"default": "DEFAULT", "flat": "FLAT", "large_biomes": "LARGEBIOMES", "amplified": "AMPLIFIED"}
	namespaced := map[string]string{"default": "minecraft:normal", "flat": "minecraft:flat", "large_biomes": "minecraft:large_biomes", "amplified": "minecraft:amplified"}
	if _, ok := legacy[value]; !ok {
		return "", errors.New("MC_WORLD_GENERATOR_INVALID")
	}
	if len(existing) > 10 && existing[:10] == "minecraft:" {
		return namespaced[value], nil
	}
	if existing == "DEFAULT" || existing == "FLAT" || existing == "LARGEBIOMES" || existing == "AMPLIFIED" {
		return legacy[value], nil
	}
	if value == "default" {
		return "default", nil
	}
	if value == "large_biomes" {
		return "largeBiomes", nil
	}
	return value, nil
}

func createMinecraftTemplate(root *os.Root, req Request, input mc.Input) (map[string]any, error) {
	items, _ := minecraftWorldTemplates(root)
	for _, item := range items {
		if item.ID != input.Values["template"] {
			continue
		}
		if !item.Available || item.Kind != "map" {
			return nil, errors.New("MC_TEMPLATE_ARTIFACT_REQUIRED")
		}
		if item.ID == "skyblock" {
			data, err := mc.SkyblockTemplate()
			if err != nil {
				return nil, err
			}
			if err = unpackMinecraftTemplate(root, input.Name, data, req.MaxBytes); err != nil {
				return nil, err
			}
			return map[string]any{"created": input.Name, "template": item.ID, "templateVersion": item.Version, "generationPending": false}, nil
		}
		if err := copyMinecraftWorld(root, item.Source, input.Name, req.MaxBytes); err != nil {
			return nil, err
		}
		return map[string]any{"created": input.Name, "template": item.ID, "templateVersion": item.Version, "generationPending": false}, nil
	}
	return nil, errors.New("MC_TEMPLATE_NOT_FOUND")
}

func minecraftAtLeast1211(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	numbers := [3]int{}
	for index, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return false
		}
		numbers[index] = value
	}
	return numbers[0] > 1 || numbers[0] == 1 && (numbers[1] > 21 || numbers[1] == 21 && numbers[2] >= 1)
}
func minecraftTemplateGameVersion(root *os.Root) string {
	if check(root, "server.jar", false, false) != nil {
		return ""
	}
	file, err := root.Open("server.jar")
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		return ""
	}
	for _, entry := range archive.File {
		if entry.Name != "version.json" || entry.UncompressedSize64 > 65536 {
			continue
		}
		source, err := entry.Open()
		if err != nil {
			return ""
		}
		var version struct {
			ID string `json:"id"`
		}
		err = json.NewDecoder(io.LimitReader(source, 65537)).Decode(&version)
		source.Close()
		if err == nil {
			return version.ID
		}
	}
	return ""
}
func unpackMinecraftTemplate(root *os.Root, name string, data []byte, limit int64) (err error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	total := int64(0)
	for _, entry := range archive.File {
		if entry.Name != "level.dat" && !(strings.HasPrefix(entry.Name, "region/") && strings.HasSuffix(entry.Name, ".mca")) || path.Clean(entry.Name) != entry.Name || strings.Contains(entry.Name, "..") || entry.Mode()&os.ModeSymlink != 0 {
			return ErrPath
		}
		total += int64(entry.UncompressedSize64)
	}
	if total > 64*1024*1024 {
		return errors.New("MC_TEMPLATE_TOO_LARGE")
	}
	if err = availableSpace(root, total, limit); err != nil {
		return err
	}
	if err = root.Mkdir(name, 0755); err != nil {
		return err
	}
	_ = root.Chown(name, 1000, 1000)
	complete := false
	defer func() {
		if !complete {
			_ = root.RemoveAll(name)
		}
	}()
	if err = root.Mkdir(path.Join(name, "region"), 0755); err != nil {
		return err
	}
	_ = root.Chown(path.Join(name, "region"), 1000, 1000)
	for _, entry := range archive.File {
		source, e := entry.Open()
		if e != nil {
			return e
		}
		file, e := root.OpenFile(path.Join(name, entry.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			source.Close()
			return e
		}
		_, e = io.CopyN(file, source, int64(entry.UncompressedSize64))
		source.Close()
		_ = file.Chown(1000, 1000)
		closeErr := file.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	complete = true
	return nil
}
