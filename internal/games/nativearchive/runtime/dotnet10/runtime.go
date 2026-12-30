// Package dotnet10 owns one pinned Microsoft runtime, separate from owner game files.
package dotnet10

import _ "embed"

//go:embed Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer []byte

const Image = "tyravex-native-dotnet10:10.0.16-83b3fb5c-v1"
const Label = "native-dotnet10-v1"
