// Package solace owns one pinned native Solace server, isolated logs and persistent worlds.
package solace

import "embed"

const Image = "tyravex-solace:27525334-ubuntu24-v2"
const Label = "solace-27525334-ubuntu24-v2"

// Launcher keeps the generic Windows command payload within its existing bound.
const Launcher = `import json,os,sys
def launch(recipe):
    if recipe.get('id')!='solace-crafting' or recipe.get('appId')!=1086950:
        raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    os.execv('/usr/bin/python3',['/usr/bin/python3','-B','/opt/tyravex/solace/control/launch.py'])
if __name__=='__main__':launch(json.loads(sys.argv[1]))
`

//go:embed runtime.Dockerfile
var Dockerfile []byte

//go:embed source.py identity.json depots.json configuration.py launch.py supervisor.py install.py
var BuildFiles embed.FS
