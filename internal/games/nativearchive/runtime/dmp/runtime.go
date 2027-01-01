// Package dmp owns the pinned, bounded .NET 10 DarkMultiPlayer server source build.
package dmp

import "embed"

const Image = "tyravex-native-dmp:dfb2bef-dotnet10-v2"
const Label = "native-dmp-dfb2bef-dotnet10-v2"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json patches.json boundary.cs boundary.csproj
var BuildFiles embed.FS
