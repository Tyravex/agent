// Package openmp owns the reviewed i386 compatibility layer on the existing native base.
package openmp

import _ "embed"

//go:embed Dockerfile
var Dockerfile []byte

const Image = "tyravex-native-openmp:libatomic-df6d8246-v1"
const Label = "native-openmp-v1"
