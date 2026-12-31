// Package openrct2 owns the pinned headless source build, fixed asset metadata and native park installer.
package openrct2

import _ "embed"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed source.py
var SourceBuilder []byte

//go:embed install.py
var Installer string

const Image = "tyravex-native-openrct2:v058-headless-v1"
const Label = "native-openrct2-v058-headless-v1"
