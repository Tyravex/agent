// Package eco owns the native image dependency used only by the compiled Eco recipe.
package eco

import _ "embed"

const Image = "tyravex-native-eco:net10-gdiplus61-v1"
const Label = "native-eco-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte
