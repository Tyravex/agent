// Package nzp owns the pinned Linux Vril build, process I/O adapter and non-audio server files.
package nzp

import "embed"

const Image = "tyravex-native-nzp:e983e288-cjson6d9f2443-io1-v1"
const Label = "native-nzp-e983e288-cjson6d9f2443-io1-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json source-files.json server-files.json source-patch.json dedicated-posix.h dedicated-io-test.c.in build-info.h vendor
var BuildFiles embed.FS
