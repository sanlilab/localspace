package contract

// Editor is an app on this machine that can open a service's directory: an editor, an IDE, the file manager or a
// terminal.
type Editor struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is editor, ide, files or terminal.
	Kind string `json:"kind"`
	// Suggested marks the JetBrains IDE made for the service's framework, else IntelliJ IDEA.
	Suggested bool `json:"suggested,omitempty"`
}

// OpenedIn is a service's directory opened in an app.
type OpenedIn struct {
	Dir    string `json:"dir"`
	Editor string `json:"editor"`
}
