package contract

import "time"

// Commit is one commit of a source's history.
type Commit struct {
	SHA     string    `json:"sha"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
}

// CommitDetail is one commit as `git show` tells it: its message, the files it changed and its patch.
type CommitDetail struct {
	Commit `tstype:",extends"`

	// Body is the message after the subject line.
	Body  string        `json:"body"`
	Files []ChangedFile `json:"files"`
	Patch string        `json:"patch"`
	// Truncated says Patch holds only its first part, the commit's patch being too large to show.
	Truncated bool `json:"truncated,omitempty"`
}

// ChangedFile is one file a commit changed, with how many lines it added and deleted; Binary has no line counts.
type ChangedFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary,omitempty"`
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
