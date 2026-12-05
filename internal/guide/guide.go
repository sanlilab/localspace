// Package guide holds the guides coding agents follow, which lo skill prints and the MCP server serves.
package guide

import (
	_ "embed"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
)

// TopicTemplate is the topic of the guide to write a template; the empty topic is the guide to use localspace.
const TopicTemplate = "template"

var (
	//go:embed use.md
	use string
	//go:embed template.md
	tmpl string
)

// Topics are the topics besides the default one.
func Topics() []string { return []string{TopicTemplate} }

// Get is the guide of topic in Markdown.
func Get(topic string) (string, error) {
	switch topic {
	case "":
		return use, nil
	case TopicTemplate:
		return tmpl, nil
	default:
		return "", contract.Errorf(contract.Invalid, "%q is not a guide topic; the topics are %s", topic,
			strings.Join(slices.Concat([]string{`""`}, Topics()), ", "))
	}
}
