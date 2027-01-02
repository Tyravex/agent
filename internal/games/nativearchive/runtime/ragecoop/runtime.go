// Package ragecoop owns the fixed .NET 10 build and bounded stock-server lifecycle.
package ragecoop

import "embed"

const Image = "tyravex-native-ragecoop:564d1467-dotnet10-v1"
const Label = "native-ragecoop-564d1467-dotnet10-v1"

// Launcher delegates directly to this compiled module's immutable entry point.
// Catalog data and owner files never provide executable code or argv here.
const Launcher = `import json,os,sys
def launch(recipe):
    if recipe.get('id')!='ragecoop' or recipe.get('eggKey')!='tyravex.ragecoop.server':
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    os.execv('/usr/bin/python3', ['/usr/bin/python3', '-B', '/opt/tyravex/ragecoop/control/launch.py'])
if __name__=='__main__':
    launch(json.loads(sys.argv[1]))
`

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json configuration.py launch.py core.csproj server.csproj TyravexHost.cs *.packages.lock.json
var BuildFiles embed.FS
