package tools

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
)

//go:embed templates/skyblock-v1.zip templates/skyblock-v1.json
var worldTemplateFiles embed.FS

const SkyblockTemplateSHA256 = "c2708ca93f7521837a24fdf736479a7e33165c9a518bdd81bd22ef7d94ebc8c0"

func SkyblockTemplate() ([]byte, error) {
	data, err := worldTemplateFiles.ReadFile("templates/skyblock-v1.zip")
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != SkyblockTemplateSHA256 {
		return nil, errors.New("MC_TEMPLATE_CHECKSUM_MISMATCH")
	}
	return data, nil
}
