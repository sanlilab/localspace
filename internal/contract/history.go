package contract

import "time"

// Commit is one commit of a source's history.
type Commit struct {
	SHA     string    `json:"sha"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
}

// SourceHistory is where a service's code comes from: its source, the work in its checkout not saved anywhere
// else, and its latest commits.
type SourceHistory struct {
	Service string   `json:"service"`
	Source  Source   `json:"source"`
	Unsaved []string `json:"unsaved"`
	Commits []Commit `json:"commits"`
}

// Remote is where a source's repository is hosted, as its origin remote says.
type Remote struct {
	// Provider is github, gitlab or bitbucket; empty for another host or a repository on this machine.
	Provider string `json:"provider,omitempty"`
	// Owner is the user, organization or group path; Name the repository's.
	Owner string `json:"owner,omitempty"`
	Name  string `json:"name"`
	// URL is the repository's web page; Avatar its owner's picture where the provider serves one by name.
	URL    string `json:"url,omitempty"`
	Avatar string `json:"avatar,omitempty"`
}
