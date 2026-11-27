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
}
