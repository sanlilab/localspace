package contract

// Profile is a set of services for one job. The services of the templates say which profiles they are in,
// or a template says it for all of its services.
type Profile struct {
	Name string `json:"name"`
	// Templates are those with a service in the profile, by name. Each of them gets a workspace of its own.
	Templates []ProfileTemplate `json:"templates"`
}

// ProfileTemplate is what a profile brings of one template.
type ProfileTemplate struct {
	Template string `json:"template"`
	// Services are the services of the template that are in the profile. They run here, unless All is set.
	Services []string `json:"services"`
	// All is set when the template itself is in the profile. Its workspace is the one that the template makes without a
	// profile: it has every service, each where the template runs it.
	All bool `json:"all,omitempty"`
	// Remotes are the remotes of the template that Services are on, by service. Only [Core.Profile] tells them.
	Remotes map[string]string `json:"remotes,omitempty"`
	// Needs are what comes with them because a service needs it. Only [Core.Profile] tells them.
	Needs []ProfileNeed `json:"needs,omitempty"`
}

// ProfileNeed is a service or a resource that comes with the services of a profile.
type ProfileNeed struct {
	Name string `json:"name"`
	// Kind is service, or the kind of a resource, such as postgres.
	Kind string `json:"kind"`
	// Remote is the remote of the template that it is on; empty when it runs here.
	Remote string `json:"remote,omitempty"`
	// By are the services that need it.
	By []string `json:"by"`
}
