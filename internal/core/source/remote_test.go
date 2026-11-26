package source_test

import (
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
)

// Most clones use the scp-like SSH form, which is not a URL; misreading it shows no repository page or picture.
func TestParseRemoteReadsEveryCloneForm(t *testing.T) {
	t.Parallel()

	cases := map[string]contract.Remote{
		"git@github.com:sanlilab/localspace.git": {
			Provider: "github", Owner: "sanlilab", Name: "localspace", URL: "https://github.com/sanlilab/localspace",
			Avatar: "https://github.com/sanlilab.png?size=80",
		},
		"https://gitlab.com/acme/platform/booking-service": {
			Provider: "gitlab", Owner: "acme/platform", Name: "booking-service",
			URL: "https://gitlab.com/acme/platform/booking-service",
		},
		"ssh://git@bitbucket.org/acme/payment.git": {
			Provider: "bitbucket", Owner: "acme", Name: "payment", URL: "https://bitbucket.org/acme/payment",
		},
		"/Users/me/repos/strapi.git": {Name: "strapi"},
	}

	for in, want := range cases {
		if got := source.ParseRemote(in); got != want {
			t.Errorf("ParseRemote(%q) = %+v, want %+v", in, got, want)
		}
	}
}
