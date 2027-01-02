// Package srb2 builds only pinned dedicated source and non-music assets, never a catalog installer.
package srb2

import "embed"

const Image = "tyravex-native-srb2:8701ef41-v1"
const Label = "native-srb2-8701ef41-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py source.zip identity.json
var BuildFiles embed.FS
