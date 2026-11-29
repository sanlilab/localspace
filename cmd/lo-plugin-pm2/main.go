//go:build unix

// Command lo-plugin-pm2 is the localspace engine plugin "pm2": it runs process services under pm2
// (https://pm2.keymetrics.io), so they show in `pm2 ls`, restart when they crash and outlive lo. Install it as
// ~/.localspace/plugins/lo-plugin-pm2 and set `engines: {process: pm2}` in config.yaml; pm2 must be on PATH. It
// builds on Unix only: its shim keeps each app in a process group.
package main

import (
	"fmt"
	"os"

	"github.com/sanlilab/localspace/sdk"
)

func main() {
	// pm2 runs every app through this binary: see shim.
	if len(os.Args) == 3 && os.Args[1] == shimArg {
		os.Exit(shim(os.Args[2]))
	}

	self, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "lo-plugin-pm2: find this binary: %v\n", err)
		os.Exit(1)
	}

	sdk.Serve(sdk.Plugin{Engines: map[string]sdk.Engine{"pm2": Engine{Shim: self}}})
}
