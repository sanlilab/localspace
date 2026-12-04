package remote_test

import (
	"testing"

	"github.com/sanlilab/localspace/internal/core/remote"
)

// A URL gives host and port to references, with the port of its scheme when it holds none; a database URL also
// gives its name. Output shows no secret: neither a reference nor the password of a user.
func TestAURLGivesItsPartsAndOutputHidesItsSecrets(t *testing.T) {
	t.Parallel()

	got := remote.Derive("postgres://app:s3cret@db.acme.com/booking?sslmode=disable")
	for attr, want := range map[string]string{"host": "db.acme.com", "port": "5432", "name": "booking"} {
		if got[attr] != want {
			t.Errorf("%s is %q, want %q", attr, got[attr], want)
		}
	}

	if https := remote.Derive("https://booking.acme.com:8443"); https["port"] != "8443" || https["name"] != "" {
		t.Errorf("an explicit port and no path: %v", https)
	}

	for raw, want := range map[string]string{
		"${secret:booking-db/qa_url}":                   "********",
		"https://u:${secret:pw}@host/db":                "https://u:********@host/db",
		"postgres://app:s3cret@db.acme.com/booking?x=1": "postgres://app:********@db.acme.com/booking?x=1",
		"https://booking.acme.com/health":               "https://booking.acme.com/health",
	} {
		if shown := remote.Hide(raw); shown != want {
			t.Errorf("Hide(%q) = %q, want %q", raw, shown, want)
		}
	}
}
