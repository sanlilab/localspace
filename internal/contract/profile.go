package contract

// Profile is a set of services for one job. The services of the templates say which profiles they are in.
type Profile struct {
	Name string `json:"name"`
	// Templates are those with a service in the profile, by name. Each of them gets a workspace of its own.
	Templates []ProfileTemplate `json:"templates"`
}

// ProfileTemplate is what a profile brings of one template.
type ProfileTemplate struct {
	Template string `json:"template"`
	// Services are the services of the template that are in the profile. They run here.
	Services []string `json:"services"`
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
