package workspacefs

import (
	"bytes"
	"encoding/base64"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"image/png"
	"io"
	"os"
)

func readSmallIcon(file io.Reader) ([]byte, error) {
	data, e := io.ReadAll(io.LimitReader(file, 262145))
	if e != nil || len(data) > 262144 {
		return nil, errors.New("MC_ICON_INVALID")
	}
	return data, nil
}
func saveMinecraftIcon(root *os.Root, input mc.Input) (map[string]any, error) {
	current := []byte{}
	if info, e := root.Lstat("server-icon.png"); e == nil {
		if !info.Mode().IsRegular() {
			return nil, ErrPath
		}
		if e = check(root, "server-icon.png", false, false); e != nil {
			return nil, e
		}
		file, e := root.Open("server-icon.png")
		if e != nil {
			return nil, e
		}
		current, e = readSmallIcon(file)
		file.Close()
		if e != nil {
			return nil, e
		}
	}
	if input.Revision == "" || input.Revision != mcHash(current) {
		return nil, ErrConflict
	}
	if input.ContentBase64 == "" {
		if len(current) > 0 {
			if e := root.Remove("server-icon.png"); e != nil {
				return nil, e
			}
		}
		return map[string]any{"restartRequired": true}, nil
	}
	data, e := base64.StdEncoding.Strict().DecodeString(input.ContentBase64)
	if e != nil || len(data) > 262144 {
		return nil, errors.New("MC_ICON_INVALID")
	}
	config, e := png.DecodeConfig(bytes.NewReader(data))
	if e != nil || config.Width != 64 || config.Height != 64 {
		return nil, errors.New("MC_ICON_INVALID")
	}
	if _, e = png.Decode(bytes.NewReader(data)); e != nil {
		return nil, errors.New("MC_ICON_INVALID")
	}
	if e = mcAtomic(root, "server-icon.png", data); e != nil {
		return nil, e
	}
	return map[string]any{"restartRequired": true}, nil
}
