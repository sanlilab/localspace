package contract

import "time"

// About is what this localspace is and where it keeps things, and, when asked, whether a newer release exists.
type About struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	// Home is localspace's state directory; Config its machine settings file.
	Home   string `json:"home"`
	Config string `json:"config"`
	// Latest is the newest published release, when the check found one.
	Latest *Release `json:"latest,omitempty"`
	// Update says Latest is newer than this binary.
	Update bool `json:"update"`
	// Check says what the update check could not tell, such as a development build or no release published; empty
	// when it did not run or found nothing to say.
	Check string `json:"check,omitempty"`
}

// Release is a published release of localspace.
type Release struct {
	Version   string    `json:"version"`
	URL       string    `json:"url"`
	Published time.Time `json:"published"`
	// Notes are what changes for the user, as its authors wrote them; none when they wrote none.
	Notes []ReleaseNote `json:"notes,omitempty"`
}

// ReleaseNote is one change of a release: what it is, in a few words, and a sentence about it. Both may hold code
// between backticks.
type ReleaseNote struct {
	Kind  ReleaseNoteKind `json:"kind"`
	Title string          `json:"title"`
	Text  string          `json:"text,omitempty"`
}

// ReleaseNoteKind says how a change of a release concerns the user.
type ReleaseNoteKind string

// The kinds of a release note.
const (
	NoteNew   ReleaseNoteKind = "new"
	NoteFixed ReleaseNoteKind = "fixed"
	// NoteDeprecated still works and goes away in a later release.
	NoteDeprecated ReleaseNoteKind = "deprecated"
	NoteRemoved    ReleaseNoteKind = "removed"
)

// ReleaseNoteKinds are all the kinds of a release note.
func ReleaseNoteKinds() []ReleaseNoteKind {
	return []ReleaseNoteKind{NoteNew, NoteFixed, NoteDeprecated, NoteRemoved}
}
