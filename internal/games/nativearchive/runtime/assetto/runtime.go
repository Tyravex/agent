// Package assetto owns the pinned Linux AssettoServer source build and corresponding GPL sources.
package assetto

import "embed"

const Image = "tyravex-native-assetto:28ee0bb-dotnet11-yaml1812-v1"
const Label = "native-assetto-28ee0bb-dotnet11-yaml1812-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json locks.json test-locks.json
var BuildFiles embed.FS
