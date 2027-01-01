// Package rehlds owns a pinned legacy CS 1.6 profile, independent of the current Vanilla installer.
package rehlds

import "embed"

const Image = "tyravex-rehlds:315896-rgd530814-v1"
const Label = "rehlds-315896-rgd530814-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json depots.json
var BuildFiles embed.FS
