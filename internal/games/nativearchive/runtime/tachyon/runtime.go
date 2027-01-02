// Package tachyon owns the pinned Java server and its real PTY console lifecycle.
package tachyon

import "embed"

const Image = "tyravex-native-tachyon:7e1ecdc0-java21-v1"
const Label = "native-tachyon-7e1ecdc0-java21-v1"

// Launcher keeps the generic Windows command payload within its existing bound.
const Launcher = `import json,os,sys
def launch(recipe):
    if recipe.get('id')!='tachyon' or recipe.get('eggKey')!='tyravex.tachyon.server':
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    os.execv('/usr/bin/python3',['/usr/bin/python3','-B','/opt/tyravex/tachyon/control/launch.py'])
if __name__=='__main__':
    launch(json.loads(sys.argv[1]))
`

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed install.py
var Installer string

//go:embed source.py identity.json configuration.py launch.py supervisor.py
var BuildFiles embed.FS
