package release

import (
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	noteSection = "## "
	noteItem    = "- "
	noteTitle   = "**"
)

// Notes reads the notes that a person wrote for a release from its text. Each is a list item under a heading that
// names its kind, "## New", "## Fixed", "## Deprecated" or "## Removed":
//
//   - **Put a whole template in a profile.** One command opens all of its services.
//
// Other headings, such as the list of pull requests that GitHub adds, give no notes.
func Notes(body string) []contract.ReleaseNote {
	var (
		notes []contract.ReleaseNote
		kind  contract.ReleaseNoteKind
		item  []string
	)

	end := func() {
		if len(item) > 0 {
			notes = append(notes, noteOf(kind, strings.Join(item, " ")))
			item = nil
		}
	}

	for line := range strings.Lines(body) {
		text := strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(line, noteSection):
			end()

			kind = noteKind(strings.TrimPrefix(text, noteSection))
		case kind == "":
		case strings.HasPrefix(line, noteItem):
			end()

			item = []string{strings.TrimPrefix(text, noteItem)}
		case text == "":
			end()
		case len(item) > 0:
			item = append(item, text)
		}
	}

	end()

	return notes
}

// noteKind is the kind that a heading names, "" for another heading.
func noteKind(heading string) contract.ReleaseNoteKind {
	kind := contract.ReleaseNoteKind(strings.ToLower(heading))
	if slices.Contains(contract.ReleaseNoteKinds(), kind) {
		return kind
	}

	return ""
}

// noteOf splits an item into its bold title and the text after it. An item without one is all title.
func noteOf(kind contract.ReleaseNoteKind, item string) contract.ReleaseNote {
	rest, bold := strings.CutPrefix(item, noteTitle)
	title, text, closed := strings.Cut(rest, noteTitle)

	if !bold || !closed {
		return contract.ReleaseNote{Kind: kind, Title: item}
	}

	return contract.ReleaseNote{Kind: kind, Title: strings.TrimSuffix(title, "."), Text: strings.TrimSpace(text)}
}
