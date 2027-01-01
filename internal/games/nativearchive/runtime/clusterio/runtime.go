// Package clusterio owns the pinned Node, npm lock and dedicated Factorio runtime.
package clusterio

import (
	"embed"
)

const Image = "tyravex-native-clusterio:212-node24240-factorio2128-v2"
const Label = "native-clusterio-212-v2"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py factorio_wrapper.py package.json package-lock.json identity.json
var BuildFiles embed.FS
