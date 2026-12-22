package contract

import (
	"fmt"
	"strings"
)

// Deps is what a request that selects services does about the services they need and the workspace would not have.
type Deps string

const (
	// DepsAsk refuses the request with a [NeedsError], for the person who made it to answer.
	DepsAsk Deps = ""
	// DepsWith adds the needed services too.
	DepsWith Deps = "with"
	// DepsWithout leaves them out: the variables that read them are not set, and nothing waits for them.
	DepsWithout Deps = "without"
)

// ServiceNeeds is a selected service and the services it needs that are not selected.
type ServiceNeeds struct {
	Service string   `json:"service"`
	Needs   []string `json:"needs"`
}

// NeedsError is the refusal of a selection whose services need others: [DepsWith] adds them, and [DepsWithout]
// goes on without them.
type NeedsError struct {
	Services []ServiceNeeds `json:"services"`
	// Add are all the services that [DepsWith] adds, those that the needed ones need included.
	Add []string `json:"add"`
}

// Reason is what is missing, one selected service after the other.
func (e *NeedsError) Reason() string {
	parts := make([]string, 0, len(e.Services))
	for _, s := range e.Services {
		parts = append(parts, s.Service+" needs "+strings.Join(s.Needs, " and "))
	}

	return strings.Join(parts, "; ")
}

func (e *NeedsError) Error() string {
	return fmt.Sprintf("%s, which the workspace does not have: --with-deps adds %s, --no-deps goes on without",
		e.Reason(), strings.Join(e.Add, " and "))
}
