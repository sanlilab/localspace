package mcp

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// coreService is the injector name of the core.
const coreService = "core"

// typed is one of lo's tools: its arguments decode into In, after they are checked against the schema inferred from
// In, and its result Out is sent as JSON.
type typed[In, Out any] struct {
	i           do.Injector
	name        string
	description string
	run         func(ctx context.Context, c contract.Core, in In) (Out, error)
	// schema is inferred on first use, so that a command other than `lo mcp` never pays for it.
	schema func() (schema, error)
}

type schema struct {
	raw      json.RawMessage
	resolved *jsonschema.Resolved
}

func tool[In, Out any](
	i do.Injector,
	name, description string,
	run func(ctx context.Context, c contract.Core, in In) (Out, error),
) contract.Tool {
	return &typed[In, Out]{
		i: i, name: name, description: description, run: run,
		schema: sync.OnceValues(func() (schema, error) {
			s, err := jsonschema.For[In](nil)
			if err != nil {
				return schema{}, err
			}

			resolved, err := s.Resolve(nil)
			if err != nil {
				return schema{}, err
			}

			raw, err := json.Marshal(s)

			return schema{raw: raw, resolved: resolved}, err
		}),
	}
}

// Spec implements [contract.Tool].
func (t *typed[In, Out]) Spec() contract.ToolSpec {
	s, _ := t.schema() // every In is a plain struct; a test infers them all.

	return contract.ToolSpec{Name: t.name, Description: t.description, InputSchema: s.raw}
}

// Call implements [contract.Tool].
func (t *typed[In, Out]) Call(ctx context.Context, input json.RawMessage) (json.RawMessage, error) {
	s, err := t.schema()
	if err != nil {
		return nil, err
	}

	var raw any
	if err = json.Unmarshal(input, &raw); err != nil {
		return nil, contract.Errorf(contract.Invalid, "arguments: %w", err)
	}

	if err = s.resolved.Validate(raw); err != nil {
		return nil, contract.Errorf(contract.Invalid, "arguments: %w", err)
	}

	var in In
	if err = json.Unmarshal(input, &in); err != nil {
		return nil, contract.Errorf(contract.Invalid, "arguments: %w", err)
	}

	c, err := do.InvokeNamed[contract.Core](t.i, coreService)
	if err != nil {
		return nil, err
	}

	out, err := t.run(ctx, c, in)
	if err != nil {
		return nil, err
	}

	// json/v2, as the dashboard's API: an empty list is [], not null.
	return jsonv2.Marshal(out)
}
