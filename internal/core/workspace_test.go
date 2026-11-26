package core_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// Two agents creating the same workspace at once must not both think they own it.
func TestNewWithATakenNameIsAConflict(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	booking := newRepo(t, root, "booking-service")
	payment := newRepo(t, root, "payment-service")

	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s, payment-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
  payment: {repo: payment-service, run: process, command: "true"}
`, booking, payment))

	req := contract.NewRequest{Name: "shop-a", Template: "shopping"}
	if _, err := c.New(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	_, err := c.New(t.Context(), req)

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.Conflict {
		t.Fatalf("got %v", err)
	}
}
