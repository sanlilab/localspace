package core

import (
	"reflect"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// A forwarder reaches one unit: a template port that several units listen on (three services on 8080, three
// Postgres instances on 5432) once forwarded to whichever came last while checkout reported all of them.
func TestCheckoutSkipsPortsSeveralUnitsListenOn(t *testing.T) {
	t.Parallel()

	ports, shared := splitShared([]canonical{
		{port: 8080, unit: "booking"}, {port: 3000, unit: "frontend"}, {port: 8080, unit: "payment"},
	})

	if want := []canonical{{port: 3000, unit: "frontend"}}; !reflect.DeepEqual(ports, want) {
		t.Errorf("forwarded %+v, want %+v", ports, want)
	}

	if want := []contract.CheckoutConflict{{Port: 8080, Units: []string{"booking", "payment"}}}; !reflect.DeepEqual(
		shared, want) {
		t.Errorf("skipped %+v, want %+v", shared, want)
	}
}
