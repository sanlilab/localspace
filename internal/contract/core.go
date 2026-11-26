package contract

import "context"

// Core is the orchestration service. The CLI's commands and the ui module's API both call it and get the same
// values back.
type Core interface {
	// ValidateTemplate checks the named template statically, without starting anything. Problems in the template
	// are data in the report; the error is for a template that cannot be found or read.
	ValidateTemplate(ctx context.Context, name string) (TemplateReport, error)
	// New resolves a workspace's sources and resources and records it, starting nothing.
	New(ctx context.Context, r NewRequest) (Workspace, error)
	// List returns every workspace.
	List(ctx context.Context) ([]Workspace, error)
	// Get returns the workspace called name.
	Get(ctx context.Context, name string) (Workspace, error)
	// Remove stops a workspace, drops its resources, removes its owned worktrees and forgets it. Without force it
	// refuses, removing nothing, while an owned worktree holds unsaved work.
	Remove(ctx context.Context, name string, force bool) (Removal, error)
	// Env is a service's resolved env, secret values masked unless reveal is set.
	Env(ctx context.Context, name, service string, reveal bool) ([]EnvVar, error)
	// SetSecret stores a secret in the store the machine settings name.
	SetSecret(ctx context.Context, path, value string) error
	// Secrets lists the paths of the stored secrets.
	Secrets(ctx context.Context) ([]string, error)
}

// NewRequest is `lo new`.
type NewRequest struct {
	Name     string `json:"name"`
	Template string `json:"template"`
	// Picks map a service or repo to a branch or a checkout path.
	Picks map[string]string `json:"picks"`
	// Match is the --match text.
	Match string `json:"match"`
	// Isolation overrides the machine settings' isolation per resource.
	Isolation map[string]Isolation `json:"isolation"`
	Share     []string             `json:"share"`
	Own       []string             `json:"own"`
	// Env maps a service to variables that override the template's.
	Env map[string]map[string]string `json:"env"`
}
