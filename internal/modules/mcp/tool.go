package mcp

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"reflect"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/guide"
)

// typeString is the JSON schema type of the enums.
const typeString = "string"

// enums are the schemas of the string types that take only some values, which a client then offers.
func enums() map[reflect.Type]*jsonschema.Schema {
	return map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[contract.Deps](): {
			Type: typeString, Enum: []any{"", string(contract.DepsWith), string(contract.DepsWithout)},
		},
		reflect.TypeFor[guideTopic](): {Type: typeString, Enum: []any{"", guide.TopicTemplate}},
		reflect.TypeFor[contract.Isolation](): {
			Type: typeString, Enum: []any{string(contract.Instance), string(contract.Database)},
		},
	}
}

// typed is one of lo's tools: its arguments decode into In, after they are checked against the schema inferred from
// In, and its result Out is sent as JSON.
type typed[In, Out any] struct {
	i           do.Injector
	name        string
	effect      contract.ToolEffect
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
	name string,
	effect contract.ToolEffect,
	description string,
	run func(ctx context.Context, c contract.Core, in In) (Out, error),
) contract.Tool {
	return &typed[In, Out]{
		i: i, name: name, effect: effect, description: description, run: run,
		schema: sync.OnceValues(func() (schema, error) {
			s, err := jsonschema.For[In](&jsonschema.ForOptions{TypeSchemas: enums()})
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

	return contract.ToolSpec{Name: t.name, Description: t.description, InputSchema: s.raw, Effect: t.effect}
}

// Call implements [contract.Tool].
func (t *typed[In, Out]) Call(
	ctx context.Context,
	input json.RawMessage,
	progress contract.ToolProgress,
) (json.RawMessage, error) {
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

	c, err := do.InvokeNamed[contract.Core](t.i, contract.CoreService)
	if err != nil {
		return nil, err
	}

	out, err := t.run(context.WithValue(ctx, progressKey{}, progress), c, in)
	if err != nil {
		return nil, err
	}

	// A guide is read as it is written, not as a JSON string full of \n.
	if text, ok := any(out).(markdown); ok {
		return json.RawMessage(text), nil
	}

	// json/v2, as the dashboard's API: an empty list is [], not null.
	return jsonv2.Marshal(out)
}

// markdown is a tool's result that is sent as it is: text, not JSON.
type markdown string

type progressKey struct{}

// report is the progress of the call ctx belongs to, for the tools that tell their steps.
func report(ctx context.Context) contract.ToolProgress {
	if p, ok := ctx.Value(progressKey{}).(contract.ToolProgress); ok && p != nil {
		return p
	}

	return func(string) {}
}
