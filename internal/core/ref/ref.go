// Package ref reads the ${...} references in template values. It is the only parser of the syntax: the
// template checker and env assembly both use it.
package ref

import (
	"fmt"
	"strings"
)

// Kinds of reference.
const (
	// Secret is ${secret:path}.
	Secret = "secret"
	// Env is ${env:NAME}.
	Env = "env"
	// Attr is ${name.attribute} of a service or resource.
	Attr = "attr"
	// Workspace is ${workspace.attribute}.
	Workspace = "workspace"
)

// Ref is one ${...} reference.
type Ref struct {
	// Raw is the whole reference, ${ and } included.
	Raw string
	// Kind is [Secret], [Env], [Attr] or [Workspace].
	Kind string
	// Name is the service or resource for [Attr], the variable for [Env]; empty otherwise.
	Name string
	// Attr is the attribute for [Attr] and [Workspace].
	Attr string
	// Path is the secret's path for [Secret].
	Path string
}

// Scan returns the references in value in order. A "$" not followed by "{" is literal. The error is for a ${
// without its closing }; a reference without a dot comes back as [Attr] with an empty Attr for the caller to report.
func Scan(value string) ([]Ref, error) {
	var refs []Ref

	_, err := Expand(value, func(r Ref) (string, error) {
		refs = append(refs, r)

		return "", nil
	})

	return refs, err
}

// Expand replaces every reference in value with what resolve returns for it.
func Expand(value string, resolve func(Ref) (string, error)) (string, error) {
	var out strings.Builder

	rest := value
	for {
		start := strings.Index(rest, "${")
		if start < 0 {
			out.WriteString(rest)

			return out.String(), nil
		}

		end := strings.IndexByte(rest[start:], '}')
		if end < 0 {
			return "", fmt.Errorf("%q has a ${ without its closing }", value)
		}

		resolved, err := resolve(parse(rest[start : start+end+1]))
		if err != nil {
			return "", err
		}

		out.WriteString(rest[:start])
		out.WriteString(resolved)
		rest = rest[start+end+1:]
	}
}

// parse reads raw, a reference with its ${ and }.
func parse(raw string) Ref {
	inner := raw[2 : len(raw)-1]

	if path, ok := strings.CutPrefix(inner, "secret:"); ok {
		return Ref{Raw: raw, Kind: Secret, Path: path}
	}

	if name, ok := strings.CutPrefix(inner, "env:"); ok {
		return Ref{Raw: raw, Kind: Env, Name: name}
	}

	name, attr, _ := strings.Cut(inner, ".")
	if name == "workspace" {
		return Ref{Raw: raw, Kind: Workspace, Attr: attr}
	}

	return Ref{Raw: raw, Kind: Attr, Name: name, Attr: attr}
}
