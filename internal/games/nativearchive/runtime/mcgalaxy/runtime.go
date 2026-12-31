// Package mcgalaxy owns the pinned SQLite-only .NET 10 source build and atomic native installer.
package mcgalaxy

import _ "embed"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed source.py
var SourceBuilder []byte

//go:embed install.py
var Installer string

const Image = "tyravex-native-mcgalaxy:v1955-dotnet10-sqlite-v1"
const Label = "native-mcgalaxy-v1955-dotnet10-sqlite-v1"
