// Package openra owns the pinned headless source build; catalogs cannot inject build commands.
package openra

import _ "embed"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed source.py
var SourceBuilder []byte

//go:embed install.py
var Installer string

const Image = "tyravex-native-openra:playtest20261026-dotnet10-v1"
const Label = "native-openra-playtest20261026-v1"
