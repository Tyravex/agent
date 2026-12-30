// Package runtime provides only pinned, reviewed Java runtime images for native JAR servers.
package runtime

import _ "embed"

//go:embed java21.Dockerfile
var Dockerfile []byte

const Image = "tyravex-native-java21:d77e090ae1f6-v1"
const Label = "native-java21-v1"
