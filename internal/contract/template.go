package contract

import (
	"context"
	"strconv"
)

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
	// File is the included file the problem is in; empty for the template file itself.
	File    string `json:"file,omitempty"`
	Line    int    `json:"line"`
	Column  int    `json:"column,omitzero"`
	Path    string `json:"path,omitempty"` // such as "services.booking.env.DATABASE_URL"
	Message string `json:"message"`
}

// At is where p is in file, such as localspace.yaml:11:5, as compilers print a position.
func (p Problem) At(file string) string {
	if p.File != "" {
		file = p.File
	}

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
	// External are what the template's services use from outside the workspace, such as a remote.
	External []TemplateExternal `json:"external,omitempty"`
	// Packages are code of a repository that services of the template use, which they follow when it changes.
	Packages []TemplatePackage `json:"packages,omitempty"`
	// Problems is how many problems validation finds; a template with problems cannot be used.
	Problems int `json:"problems"`
	// Usage is what its workspaces used on average, nil until something was recorded or with recording off.
	Usage *TemplateUsage `json:"usage,omitempty"`
}

// TemplatePackage is a package that services of a template use from one of its repositories.
type TemplatePackage struct {
	Name      string   `json:"name"`
	Repo      string   `json:"repo"`
	Path      string   `json:"path,omitempty"`
	Consumers []string `json:"consumers"`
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
	// Setup is what runs before each start: the install, the template's or the one discovery found, then the
	// template's setup.
	Setup  string `json:"setup,omitempty"`
	Port   int    `json:"port,omitzero"`
	Expose bool   `json:"expose"`
	Shared bool   `json:"shared"`
	// Shareable: the template lets workspaces share it (shareable or shared); nothing else may be shared.
	Shareable bool `json:"shareable"`
	// Remotes are the deployments of the service that run elsewhere, which a workspace may use instead; Default is
	// the one it uses unless it chooses otherwise.
	Remotes       []TemplateRemote `json:"remotes,omitempty"`
	DefaultRemote string           `json:"defaultRemote,omitempty"`
	// Attrs are the names of the attributes, besides the built-in ones, that the service has when it runs here.
	// Every remote of the service gives each of them.
	Attrs []string `json:"attrs,omitempty"`
	// Needs are the other services that the service depends on or reads in its env.
	Needs []string `json:"needs,omitempty"`
	// Profiles are the names of the sets of services that the service is in; see [Profile].
	Profiles []string `json:"profiles,omitempty"`
	// Restart and Health are the template's rules with the defaults filled in; nil when it sets none.
	Restart *TemplateRestart `json:"restart,omitempty"`
	Health  *TemplateHealth  `json:"health,omitempty"`
	// Requires are what the service needs this machine to have when it runs as a process.
	Requires []TemplateRequirement `json:"requires,omitempty"`
	// Limits are the most memory and CPUs the service may use; nil when the template sets none.
	Limits *Limits `json:"limits,omitempty"`
	// Watch are the patterns of the files whose change makes lo install the service's dependencies again and start
	// it again: the template's, else the lockfiles in the repository's checkout now.
	Watch []string `json:"watch,omitempty"`
}

// TemplateRequirement is one thing a service needs: a program (Bin), a system library (Lib) or a command that must
// exit 0 (Check), with a Version constraint for the first two and a Hint that says how to get it.
type TemplateRequirement struct {
	Bin     string `json:"bin,omitempty"`
	Lib     string `json:"lib,omitempty"`
	Check   string `json:"check,omitempty"`
	Version string `json:"version,omitempty"`
	Hint    string `json:"hint,omitempty"`
}

// TemplateRestart is the restart rules of a service. Delay and Window are durations such as 1s and 10m.
type TemplateRestart struct {
	Policy string `json:"policy"`
	Delay  string `json:"delay"`
	Max    int    `json:"max"`
	Window string `json:"window"`
}

// TemplateHealth is the health rules of a service. Check is a path, a command, or empty for the service's ready
// check; Every and Timeout are durations such as 30s.
type TemplateHealth struct {
	Check   string `json:"check,omitempty"`
	Every   string `json:"every"`
	Timeout string `json:"timeout"`
	Retries int    `json:"retries"`
	Restart bool   `json:"restart,omitempty"`
}

// TemplateExternal is an external part of a template: one remote, given by URL, or the sources it tries in order.
type TemplateExternal struct {
	Name string `json:"name"`
	// URL is set for a part that is one remote.
	URL string `json:"url,omitempty"`
	// Sources are the sources of from, in order.
	Sources []TemplateSource `json:"sources,omitempty"`
	// Service is the service a workspace source reaches.
	Service string `json:"service,omitempty"`
	Start   bool   `json:"start,omitempty"`
	Create  bool   `json:"create,omitempty"`
	// UsedBy are the services that read the part in their env.
	UsedBy []string `json:"usedBy"`
}

// TemplateSource is one source of an external part: a workspace by template and ref, or a remote, by name when it has
// one.
type TemplateSource struct {
	Template string `json:"template,omitempty"`
	Ref      string `json:"ref,omitempty"`
	// Context is the context a workspace source matches: same, or a fixed one.
	Context string `json:"context,omitempty"`
	Name    string `json:"name,omitempty"`
	URL     string `json:"url,omitempty"`
}

// TemplateRemote is a remote of a service or resource, as the template writes it, with secrets masked.
type TemplateRemote struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Attrs are the attributes the remote lists.
	Attrs map[string]string `json:"attrs,omitempty"`
}

// RepoBranches is what a workspace form offers for one repository of a template: its branches, read from git, and
// the branch an empty choice takes. Git is the only source system.
type RepoBranches struct {
	Repo     string   `json:"repo"`
	Services []string `json:"services"`
	// Remote is where origin points, for the repo's avatar and links.
	Remote Remote `json:"remote,omitzero"`
	// Branches are the local branches and those that origin has now, by name.
	Branches []string `json:"branches"`
	// Default is what an empty choice takes: the only branch the match finds, else the template's default ref.
	Default string `json:"default"`
	// Matched says that Default is a branch that the match found.
	Matched bool `json:"matched"`
	// Problem says why there is no default, such as a match that finds several branches, or that origin did not
	// answer, so the branches can be old.
	Problem string `json:"problem,omitempty"`
}

// TemplateResource is one resource of a template.
type TemplateResource struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Version is the major version the resource runs: the one the template asks for, else the kind's default; 0 for a
	// kind without versions.
	Version int `json:"version,omitzero"`
	// DefaultVersion says the template names no version, so the resource runs the kind's default.
	DefaultVersion bool `json:"defaultVersion,omitempty"`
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
	// Remotes and DefaultRemote are as for a service.
	Remotes       []TemplateRemote `json:"remotes,omitempty"`
	DefaultRemote string           `json:"defaultRemote,omitempty"`
	// Image replaces the kind's official image; such a resource always runs as its own instance.
	Image string `json:"image,omitempty"`
}

// TemplateFileName is the template file inside a template's directory.
const TemplateFileName = "localspace.yaml"

// DraftRequest is what `lo init` asks for.
type DraftRequest struct {
	// Dir is the directory whose repositories are drafted; Name the template's name, Dir's base name when empty.
	Dir    string `json:"dir"`
	Name   string `json:"name,omitempty"`
	Force  bool   `json:"force,omitempty"`
	DryRun bool   `json:"dryRun,omitempty"`
	// Progress receives each step twice: running, then finished. None when nil.
	Progress func(DraftStep) `json:"-"`
}

// TemplateDrafter is a [Core] that drafts a template from the repositories on this machine. It is optional: only a
// core that reads the directories of whoever asks, as the one in the lo that they run does, can be one.
type TemplateDrafter interface {
	// DraftTemplate drafts a template from the repositories in r.Dir and below, writes it into the first template
	// directory, unless it is a dry run, and validates it as lo new would.
	DraftTemplate(ctx context.Context, r DraftRequest) (TemplateDraft, error)
}

// TemplateDraft is what `lo init` drafted from the repositories under a directory: the template's YAML, every guess
// in it marked with a `# lo init:` comment, and what validating it found.
type TemplateDraft struct {
	Template string `json:"template"`
	// File is where the draft was written; empty for a dry run, which only prints it.
	File string `json:"file,omitempty"`
	YAML string `json:"yaml"`
	// Steps are what was found and what was left out, in order.
	Steps []DraftStep `json:"steps"`
	// Guesses is how many `# lo init:` comments the YAML holds, the places a person must review.
	Guesses  int       `json:"guesses"`
	Problems []Problem `json:"problems"`
}

// Failure reports a draft that does not pass the template's own validation, so `lo init` exits non-zero after
// printing it rather than leaving a template that `lo new` would refuse.
func (d TemplateDraft) Failure() error {
	if len(d.Problems) == 0 {
		return nil
	}

	return Errorf(Invalid, "the draft of %s has %d validation problems; see lo template validate %s",
		d.Template, len(d.Problems), d.Template)
}

// DraftStatus says how sure a step of `lo init` is.
type DraftStatus string

// Draft statuses.
const (
	// DraftRunning is a step under way; it is followed by the same step finished.
	DraftRunning DraftStatus = "running"
	// DraftCertain is read from a file as it is written.
	DraftCertain DraftStatus = "certain"
	// DraftGuess is inferred, or something left out, for a person to review; what it put in the YAML carries a
	// `# lo init:` comment.
	DraftGuess DraftStatus = "guess"
)

// DraftStep is one step of drafting a template, as `lo init` prints it.
type DraftStep struct {
	Status DraftStatus `json:"status"`
	Text   string      `json:"text"`
}
