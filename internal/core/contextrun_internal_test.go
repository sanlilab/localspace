package core

import (
	"slices"
	"testing"
)

// backend and frontend read each other, so one of them starts before what it reads. That is the one whose services do
// not wait. payment, which only one of them reads, starts before both.
func TestTheStartOrderOfAContext(t *testing.T) {
	t.Parallel()

	type links = map[string][]string

	for _, tc := range []struct {
		name         string
		reads, waits links
		want         []string
	}{
		{"they read nothing", nil, nil, []string{"backend", "frontend", "payment"}},
		{
			"one reads the others",
			links{"backend": {"payment", "frontend"}},
			nil,
			[]string{"frontend", "payment", "backend"},
		},
		{
			"the backend waits",
			links{"backend": {"frontend"}, "frontend": {"backend", "payment"}},
			links{"backend": {"frontend"}},
			[]string{"payment", "frontend", "backend"},
		},
		{
			"the frontend waits",
			links{"backend": {"frontend", "payment"}, "frontend": {"backend"}},
			links{"frontend": {"backend"}},
			[]string{"payment", "backend", "frontend"},
		},
		{
			"both wait",
			links{"backend": {"frontend"}, "frontend": {"backend"}},
			links{"backend": {"frontend"}, "frontend": {"backend"}},
			[]string{"frontend", "backend", "payment"},
		},
		{
			"one of a circle of three waits",
			links{"backend": {"frontend"}, "frontend": {"payment"}, "payment": {"backend"}},
			links{"payment": {"backend"}},
			[]string{"backend", "frontend", "payment"},
		},
	} {
		if got := readersLast(
			[]string{"backend", "frontend", "payment"},
			tc.reads,
			tc.waits,
		); !slices.Equal(
			got,
			tc.want,
		) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
