// Package nativeruntime owns the reviewed Linux environment shared by native game installers.
package nativeruntime

import _ "embed"

const BaseImage = "docker.io/steamcmd/steamcmd@sha256:a42d62fd3bf4f0a70d4d83c16dfd03a080a50ab02dab91cf2e32e6084e14a509"

// Retain the deployed image identity; archive games never execute its Steam tooling.
const Image = "tyravex-steam-game-runtime:a42d62fd3bf4-v6"
const Label = "native-steam-v6"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed bounded_file.py
var BoundedFiles string

//go:embed stdin_supervisor.py
var StdinSupervisor string
