package contract

import "strconv"

// TemplateReport is the result of checking one template.
type TemplateReport struct {
	Template string    `json:"template"`
	File     string    `json:"file"`
	Problems []Problem `json:"problems"`
}

// Failure reports a template with problems as an invalid request, so `lo template validate` exits non-zero after
// listing them.
func (r TemplateReport) Failure() error {
	if len(r.Problems) == 0 {
		return nil
	}

	if len(r.Problems) == 1 {
		return Errorf(Invalid, "template %s has 1 problem", r.Template)
	}

	return Errorf(Invalid, "template %s has %d problems", r.Template, len(r.Problems))
}

// Problem is one mistake in a template, at the line and column of the value it is about.
type Problem struct {
	Line    int    `json:"line"`
	Column  int    `json:"column,omitzero"`
	Path    string `json:"path,omitempty"` // such as "services.booking.env.DATABASE_URL"
	Message string `json:"message"`
}

// At is where p is in file, such as localspace.yaml:11:5, as compilers print a position.
func (p Problem) At(file string) string {
	if p.Line > 0 {
		file += ":" + strconv.Itoa(p.Line)
	}

	if p.Column > 0 {
		file += ":" + strconv.Itoa(p.Column)
	}

	return file
}

// TemplateSummary is a template as a workspace form needs it: what can be picked, isolated and shared.
type TemplateSummary struct {
	Name       string             `json:"name"`
	Dir        string             `json:"dir"`
	DefaultRef string             `json:"defaultRef"`
	Repos      []string           `json:"repos"`
	Services   []TemplateService  `json:"services"`
	Resources  []TemplateResource `json:"resources"`
	// Problems is how many problems validation finds; a template with problems cannot be used.
	Problems int `json:"problems"`
	// Usage is what its workspaces used on average, nil until something was recorded or with recording off.
	Usage *TemplateUsage `json:"usage,omitempty"`
}

// TemplateService is one service of a template. Run and Framework come from the template, else from discovery in
// the repository's checkout as it is now; a workspace decides again from the source it runs.
type TemplateService struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
	// Remote is where the repo's origin points, for its avatar, host and link; empty for an image service.
	Remote Remote `json:"remote,omitzero"`
	// Image is the prebuilt image an image service runs, which has no repo.
	Image     string  `json:"image,omitempty"`
	Run       RunKind `json:"run"`
	Framework string  `json:"framework,omitempty"`
	Port      int     `json:"port,omitzero"`
	Expose    bool    `json:"expose"`
	Shared    bool    `json:"shared"`
	// Shareable: the template lets workspaces share it (shareable or shared); nothing else may be shared.
	Shareable bool `json:"shareable"`
}

// RepoBranches is what a workspace form offers for one repository of a template: its branches, read from git, and
// the branch an empty choice takes. Git is the only source system.
type RepoBranches struct {
	Repo     string   `json:"repo"`
	Services []string `json:"services"`
	// Remote is where origin points, for the repo's avatar and links.
	Remote Remote `json:"remote,omitzero"`
	// Branches are the local branches and origin's, by name, without fetching first.
	Branches []string `json:"branches"`
	// Default is what an empty choice takes: the only branch the match finds, else the template's default ref.
	Default string `json:"default"`
	// Problem says why there is no default, such as a match that finds several branches; empty when there is one.
	Problem string `json:"problem,omitempty"`
}

// TemplateResource is one resource of a template.
type TemplateResource struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Version is the major version the template asks for; 0 when it leaves it to the provider.
	Version int `json:"version,omitzero"`
	// UsedBy are the services that refer to the resource in their env or mount it.
	UsedBy []string `json:"usedBy"`
	// Seeded says the template fills it from a file or a command when it is made.
	Seeded       bool `json:"seeded,omitempty"`
	ReadonlyRole bool `json:"readonlyRole,omitempty"`
	// Isolation is what a new workspace gets without --isolation: this machine's default for the kind, else instance.
	Isolation Isolation `json:"isolation"`
	// Shareable says the kind can live as a database on a shared server (lo new --isolation <name>=database).
	Shareable bool `json:"shareable"`
	// Shared says only shared services use it, so it lives with their shared instance rather than per workspace.
	Shared bool `json:"shared"`
}
