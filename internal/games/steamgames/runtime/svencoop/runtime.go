// Package svencoop owns a pinned server-only native Sven Co-op installation.
package svencoop

import "embed"

const Image = "tyravex-svencoop:16648738-ubuntu24-v1"
const Label = "svencoop-16648738-ubuntu24-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json depots.json
var BuildFiles embed.FS
