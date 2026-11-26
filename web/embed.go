// Package web holds the dashboard's built frontend, embedded in the binary. `make build` builds
// web/dist with pnpm first; a binary built without it embeds only web/dist/.gitkeep and says so in the browser.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist is the built frontend: index.html and its assets.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist is embedded at build time, so it always exists
	}

	return sub
}
