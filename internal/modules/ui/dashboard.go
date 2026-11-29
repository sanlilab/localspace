package ui

import (
	"embed"
	"io/fs"
)

// dashboardFiles is the dashboard's built frontend (dashboard/, a Vite app), embedded in the binary. `make build`
// builds dashboard/dist with pnpm first; a binary built without it embeds only dashboard/dist/.gitkeep and says so
// in the browser.
//
//go:embed all:dashboard/dist
var dashboardFiles embed.FS

// dashboardDist is the built frontend: index.html and its assets.
func dashboardDist() fs.FS {
	sub, err := fs.Sub(dashboardFiles, "dashboard/dist")
	if err != nil {
		panic(err) // dist is embedded at build time, so it always exists
	}

	return sub
}
