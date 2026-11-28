package mcp

import (
	"slices"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// A unit that writes a lot must not push the others out of logs: a database's startup lines once left none of a
// workspace's services in the last lines an agent read.
func TestTailKeepsEachUnitsLastLines(t *testing.T) {
	t.Parallel()

	tl := newTail(2)

	for _, l := range []contract.LogLine{
		{Unit: "web", Line: "w1"},
		{Unit: "web", Line: "w2"},
		{Unit: "web", Line: "w3"},
		{Unit: "db", Line: "d1"},
		{Unit: "db", Line: "d2"},
		{Unit: "db", Line: "d3"},
		{Unit: "db", Line: "d4"},
		{Unit: "db", Line: "d5"},
	} {
		_ = tl.add(l)
	}

	var got []string
	for _, l := range tl.lines() {
		got = append(got, l.Unit+":"+l.Line)
	}

	if want := []string{"web:w2", "web:w3", "db:d4", "db:d5"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
