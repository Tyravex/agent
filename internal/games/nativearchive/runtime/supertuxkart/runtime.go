// Package supertuxkart builds pinned upstream headless source and positive-listed assets.
package supertuxkart

import "embed"

const Image = "tyravex-native-supertuxkart:1fb491f5-r18614-v1"
const Label = "native-supertuxkart-1fb491f5-r18614-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json configuration.py launch.py supervisor.py server_query.py
var BuildFiles embed.FS
