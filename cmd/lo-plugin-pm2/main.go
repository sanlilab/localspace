// Command lo-plugin-pm2 is the localspace engine plugin "pm2": it runs process services under pm2
// (https://pm2.keymetrics.io), so they show in `pm2 ls`, restart when they crash and outlive lo. Install it as
// ~/.localspace/plugins/lo-plugin-pm2 and set `engines: {process: pm2}` in config.yaml; pm2 must be on PATH.
package main

import "github.com/sanlilab/localspace/sdk"

func main() {
	sdk.Serve(sdk.Plugin{Engines: map[string]sdk.Engine{"pm2": Engine{}}})
}
