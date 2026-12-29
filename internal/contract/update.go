package contract

// Update is what the dashboard knows of a newer localspace, and how far the update to it is.
type Update struct {
	// Current is the version of the lo that serves the dashboard.
	Current string `json:"current"`
	// News are the releases newer than Current, the newest first; none when Current is the newest.
	News []Release `json:"news,omitempty"`
	// Homebrew says that Homebrew installed this lo, so only Homebrew updates it.
	Homebrew bool `json:"homebrew,omitempty"`
	// Progress is the update that runs; nil when none does.
	Progress *UpdateProgress `json:"progress,omitempty"`
	// Error says why the last update from the dashboard failed; Notes are what it left for the user to do.
	Error string   `json:"error,omitempty"`
	Notes []string `json:"notes,omitempty"`
}

// UpdateProgress is how far an update is.
type UpdateProgress struct {
	Step UpdateStep `json:"step"`
	// Percent is that of the whole update, from 0 to 100.
	Percent int `json:"percent"`
}

// UpdateStep is what an update does now.
type UpdateStep string

// The steps of an update, in their order.
const (
	UpdateDownload UpdateStep = "download"
	UpdateCheck    UpdateStep = "check"
	UpdateInstall  UpdateStep = "install"
	UpdatePlugins  UpdateStep = "plugins"
	UpdateRestart  UpdateStep = "restart"
)
