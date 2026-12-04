package workspacefs

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

var minecraftWorldName = regexp.MustCompile(`^[\pL\pN][\pL\pN _-]{0,63}$`)

type minecraftWorld struct {
	Name       string   `json:"name"`
	Active     bool     `json:"active"`
	Generated  bool     `json:"generated"`
	Bytes      int64    `json:"bytes"`
	Dimensions []string `json:"dimensions"`
	ModifiedAt string   `json:"modifiedAt"`
}

func mcWalk(root *os.Root, name string, visit func(string, fs.FileInfo) error) (int64, error) {
	var size int64
	count := 0
	err := fs.WalkDir(root.FS(), name, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		count++
		if count > 200000 {
			return errors.New("MC_SCAN_LIMIT")
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return ErrPath
		}
		info, e := entry.Info()
		if e != nil {
			return e
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return ErrPath
		}
		if info.Mode().IsRegular() {
			size += info.Size()
		}
		if visit != nil {
			return visit(current, info)
		}
		return nil
	})
	return size, err
}
func mcWorldPaths(world minecraftWorld) []string {
	result := []string{world.Name}
	for _, dimension := range world.Dimensions {
		if dimension == "nether" {
			result = append(result, world.Name+"_nether")
		}
		if dimension == "end" {
			result = append(result, world.Name+"_the_end")
		}
	}
	return result
}
func minecraftWorlds(root *os.Root) (map[string]any, error) {
	data, props, e := mcProperties(root)
	if e != nil {
		return nil, e
	}
	active := props["level-name"]
	if active == "" {
		active = "world"
	}
	directory, e := root.Open(".")
	if e != nil {
		return nil, e
	}
	entries, e := directory.ReadDir(4097)
	directory.Close()
	if e != nil && !errors.Is(e, io.EOF) {
		return nil, e
	}
	if len(entries) > 4096 {
		return nil, errors.New("MC_SCAN_LIMIT")
	}
	worlds := []minecraftWorld{}
	candidates := map[string]minecraftWorld{}
	fingerprints := map[string]string{}
	for _, entry := range entries {
		if !entry.IsDir() || !minecraftWorldName.MatchString(entry.Name()) {
			continue
		}
		generated := false
		if info, e := root.Lstat(path.Join(entry.Name(), "level.dat")); e == nil && info.Mode().IsRegular() {
			generated = true
		}
		if !generated {
			info, e := root.Lstat(path.Join(entry.Name(), ".tyravex-world.json"))
			if e != nil || !info.Mode().IsRegular() {
				continue
			}
		}
		info, e := entry.Info()
		if e != nil {
			return nil, e
		}
		hash := sha256.New()
		size, e := mcWalk(root, entry.Name(), func(name string, info fs.FileInfo) error {
			_, err := fmt.Fprintf(hash, "%s\x00%d\x00%d\n", name, info.Size(), info.ModTime().UnixNano())
			return err
		})
		if e != nil {
			return nil, e
		}
		candidates[entry.Name()] = minecraftWorld{Name: entry.Name(), Active: entry.Name() == active, Generated: generated, Bytes: size, Dimensions: []string{}, ModifiedAt: info.ModTime().UTC().Format(time.RFC3339)}
		fingerprints[entry.Name()] = fmt.Sprintf("%x", hash.Sum(nil))
	}
	for name, world := range candidates {
		dimension := false
		for _, suffix := range []string{"_nether", "_the_end"} {
			if strings.HasSuffix(name, suffix) {
				_, dimension = candidates[strings.TrimSuffix(name, suffix)]
				if dimension {
					break
				}
			}
		}
		if dimension {
			continue
		}
		for _, pair := range []struct{ suffix, label string }{{"_nether", "nether"}, {"_the_end", "end"}} {
			if part, ok := candidates[name+pair.suffix]; ok {
				world.Dimensions = append(world.Dimensions, pair.label)
				world.Bytes += part.Bytes
			}
		}
		if info, e := root.Lstat(path.Join(name, "DIM-1")); e == nil && info.IsDir() {
			world.Dimensions = append(world.Dimensions, "DIM-1")
		}
		if info, e := root.Lstat(path.Join(name, "DIM1")); e == nil && info.IsDir() {
			world.Dimensions = append(world.Dimensions, "DIM1")
		}
		_, e := mcWalk(root, path.Join(name, "dimensions"), func(current string, info fs.FileInfo) error {
			if info.IsDir() && strings.HasSuffix(current, "/region") {
				world.Dimensions = append(world.Dimensions, strings.TrimSuffix(strings.TrimPrefix(current, name+"/dimensions/"), "/region"))
			}
			return nil
		})
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		for _, member := range mcWorldPaths(world) {
			if active == member || strings.HasPrefix(active, member+"/") {
				world.Active = true
			}
		}
		worlds = append(worlds, world)
	}
	sort.Slice(worlds, func(i, j int) bool { return worlds[i].Name < worlds[j].Name })
	encoded, _ := json.Marshal(struct {
		Worlds       []minecraftWorld
		Fingerprints map[string]string
	}{worlds, fingerprints})
	templates, templateRevision := minecraftWorldTemplates(root)
	revision := append(append(data, encoded...), templateRevision...)
	return map[string]any{"revision": mcHash(revision), "worlds": worlds, "generators": []string{"default", "flat", "large_biomes", "amplified"}, "templates": templates}, nil
}
