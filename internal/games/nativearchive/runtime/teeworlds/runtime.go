// Package teeworlds owns the pinned headless source/map build and private console adapter.
package teeworlds

import "embed"

const Image = "tyravex-native-teeworlds:4fc25a17-v1"
const Label = "native-teeworlds-4fc25a17-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json configuration.py launch.py supervisor.py econ.py
var BuildFiles embed.FS
