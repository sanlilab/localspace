package contract

import (
	"fmt"
	"strings"
)

// Plan is what lo new and lo up of a template would need and do on this machine, found without a clone, a fetch, a
// worktree or a start. It names secrets and never holds a value of one.
type Plan struct {
	Template string `json:"template"`
	// Ready means that nothing in Problems is in the way.
	Ready bool `json:"ready"`
	// Problems are what would make lo new or lo up refuse or fail, each with how to fix it when there is a fix.
	Problems  []string          `json:"problems"`
	Repos     []PlanRepo        `json:"repos"`
	Services  []PlanService     `json:"services"`
	Resources []PlanResource    `json:"resources"`
	External  []RemoteUnit      `json:"external"`
	Engines   []PlanEngine      `json:"engines"`
	Requires  []PlanRequirement `json:"requires"`
	Secrets   []PlanSecret      `json:"secrets"`
	// Variables are the variables of the shell that ${env:NAME} reads.
	Variables []PlanVariable `json:"variables"`
	// Needs are the services that selected ones need and that are not selected; the plan goes on without them.
	Needs []ServiceNeeds `json:"needs,omitempty"`
	// Absent are the services of the template that the workspace would not have.
	Absent []string `json:"absent,omitempty"`
	// Domains are those of the template that this machine does not answer yet.
	Domains []string `json:"domains,omitempty"`
}

// PlanRepo is a repository the workspace would run code from.
type PlanRepo struct {
	Repo string `json:"repo"`
	// Services run from it; none for a repository that only holds a package.
	Services []string `json:"services"`
	// URL is what lo clones it from; empty for a checkout the template gives by path.
	URL string `json:"url,omitempty"`
	// Dir is its checkout or clone on this machine.
	Dir string `json:"dir"`
	// Clone means that it is not on this machine yet and lo new clones it.
	Clone bool `json:"clone"`
	// Ref is the branch the workspace would take, and Location where it is.
	Ref      string   `json:"ref,omitempty"`
	ChosenBy ChosenBy `json:"chosenBy,omitempty"`
	Location Location `json:"location,omitempty"`
	Problem  string   `json:"problem,omitempty"`
}

// PlanService is a service the workspace would have.
type PlanService struct {
	Name string `json:"name"`
	Repo string `json:"repo,omitempty"`
	// Run, Command, Framework and Engine are how it would run here; empty for a remote, and Run is empty too when
	// that is known only once its repository is cloned.
	Run       RunKind `json:"run,omitempty"`
	Command   string  `json:"command,omitempty"`
	Framework string  `json:"framework,omitempty"`
	Engine    string  `json:"engine,omitempty"`
	// Shared means that it uses an instance that workspaces share.
	Shared bool `json:"shared,omitempty"`
	// Remote is where it runs when it does not run here.
	Remote *RemoteUnit `json:"remote,omitempty"`
}

// PlanResource is a resource the workspace would have.
type PlanResource struct {
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Version   int         `json:"version,omitempty"`
	Isolation Isolation   `json:"isolation,omitempty"`
	Remote    *RemoteUnit `json:"remote,omitempty"`
}

// PlanEngine is an engine that would run units.
type PlanEngine struct {
	Name    string `json:"name"`
	Problem string `json:"problem,omitempty"`
}

// PlanStatus says whether this machine has something a plan needs.
type PlanStatus string

const (
	// PlanOK means that this machine has it.
	PlanOK PlanStatus = "ok"
	// PlanMissing means that it does not, or not in the version that is needed.
	PlanMissing PlanStatus = "missing"
	// PlanUnknown means that it cannot tell yet: only a cloned repository can, or the secret store fails.
	PlanUnknown PlanStatus = "unknown"
)

// PlanRequirement is a program, a library or a check that a service needs to run as a process.
type PlanRequirement struct {
	TemplateRequirement

	Service string     `json:"service"`
	Status  PlanStatus `json:"status"`
	Problem string     `json:"problem,omitempty"`
}

// PlanSecret is a secret that would be read.
type PlanSecret struct {
	Path   string     `json:"path"`
	Status PlanStatus `json:"status"`
	// UsedBy are the services that read it.
	UsedBy []string `json:"usedBy"`
}

// SecretCheck is which secrets the services of a template read, and whether the secret store has them. It never holds
// a value of one.
type SecretCheck struct {
	// Template is the name of the template, or of the repository whose .localspace.yaml was checked.
	Template string       `json:"template"`
	Secrets  []PlanSecret `json:"secrets"`
	// Problems are why the check cannot tell everything: the secret store fails, or an external part that a service
	// reads has no source, so what it gives is not known.
	Problems []string `json:"problems"`
}

// Failure reports a check that did not find every secret, so `lo secret check` exits non-zero after printing it.
func (s SecretCheck) Failure() error {
	problems := s.Problems
	missing := 0

	for _, secret := range s.Secrets {
		if secret.Status == PlanMissing {
			missing++
		}
	}

	if missing > 0 {
		problems = append([]string{
			fmt.Sprintf("missing %d of %d secrets; store each with lo secret set <path>", missing, len(s.Secrets)),
		}, problems...)
	}

	if len(problems) == 0 {
		return nil
	}

	return Errorf(NotFound, "%s", strings.Join(problems, "; "))
}

// PlanVariable is a variable of the shell that would be read.
type PlanVariable struct {
	Name   string     `json:"name"`
	Status PlanStatus `json:"status"`
	UsedBy []string   `json:"usedBy"`
}
