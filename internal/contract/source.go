package contract

// Source is where one repository's code comes from in a workspace. Every service of the repository runs
// from it.
type Source struct {
	Repo     string   `json:"repo"`
	Services []string `json:"services"`
	// Ref is the branch, or the default ref, the source follows.
	Ref      string   `json:"ref"`
	ChosenBy ChosenBy `json:"chosenBy"`
	Location Location `json:"location"`
	// Worktree is the existing worktree that has Ref checked out, when Location is InWorktree.
	Worktree string `json:"worktree,omitempty"`
	// Commit is the commit Ref pointed at when the source was resolved.
	Commit string `json:"commit"`
	// Path is the checkout the workspace runs from, once materialized.
	Path string `json:"path,omitempty"`
	// Owned means localspace created the checkout and may remove it.
	Owned bool `json:"owned"`
	// Remote is where the repository is hosted; reported, never recorded.
	Remote Remote `json:"remote,omitzero"`
}

// ChosenBy says how a source's ref was chosen.
type ChosenBy string

const (
	// ChosenExplicitly means svc=ref or repo=ref.
	ChosenExplicitly ChosenBy = "explicit"
	// ChosenByMatch means the only branch matching --match.
	ChosenByMatch ChosenBy = "match"
	// ChosenByDefault means the template's defaults.ref.
	ChosenByDefault ChosenBy = "default"
)

// Location says where a source's ref was found, which decides how its worktree is made.
type Location string

const (
	// InWorktree means the branch is already checked out in a worktree, which is used as it is and never removed.
	InWorktree Location = "worktree"
	// Local means a local branch that no worktree has checked out.
	Local Location = "local"
	// OnOrigin means the branch, or the default ref, is taken from origin.
	OnOrigin Location = "origin"
)
