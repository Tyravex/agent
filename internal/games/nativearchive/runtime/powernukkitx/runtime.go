// Package powernukkitx owns the reviewed YAML dependency for this game only.
package powernukkitx

import _ "embed"

//go:embed runtime.Dockerfile
var Dockerfile []byte

const Image = "tyravex-native-powernukkitx:java21-yaml601-v1"
const Label = "native-powernukkitx-v1"
