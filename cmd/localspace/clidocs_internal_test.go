package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/modules/pluginhost"
)

// cliDocs is where the command reference lives in the documentation site, one page for each command.
const cliDocs = "../../docs/src/content/docs/reference/cli"

// cliBase is the site path of cliDocs: the site's base (docs/astro.config.mjs) and the directory.
const cliBase = "/localspace/reference/cli/"

// TestCLIReference keeps the command reference in step with lo: a command, flag or help text that changed without
// `make docs-cli` fails here. With UPDATE_CLI_DOCS set, it writes the reference instead.
func TestCLIReference(t *testing.T) {
	// No plugin commands and no machine settings in the reference: only what every lo has.
	t.Setenv("LOCALSPACE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	k, err := newKernel(kernel.Options{Stdout: io.Discard, Stderr: io.Discard}, pluginhost.Module{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{}
	collectPages(k.Root(), want)

	if os.Getenv("UPDATE_CLI_DOCS") != "" {
		writePages(t, want)

		return
	}

	got := readPages(t)
	for name, page := range want {
		if got[name] != page {
			t.Errorf("%s is not the reference of lo's commands; run make docs-cli", name)
		}
	}

	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s documents no command of lo; run make docs-cli", name)
		}
	}
}

func documented(c *cobra.Command) bool {
	return !c.Hidden && c.Name() != "help" && c.Name() != "completion"
}

func collectPages(c *cobra.Command, pages map[string]string) {
	pages[slug(c)+".md"] = cliPage(c)

	for _, sub := range c.Commands() {
		if documented(sub) {
			collectPages(sub, pages)
		}
	}
}

func slug(c *cobra.Command) string {
	return strings.ReplaceAll(c.CommandPath(), " ", "-")
}

func link(c *cobra.Command) string {
	return fmt.Sprintf("[%s](%s%s/)", c.CommandPath(), cliBase, slug(c))
}

func sentence(s string) string {
	if s == "" || strings.HasSuffix(s, ".") {
		return s
	}

	return s + "."
}

// capitalize starts a flag's usage, lowercase as cobra has it, with a capital letter, unless its first word is a
// name such as service.KEY.
func capitalize(s string) string {
	word, _, _ := strings.Cut(s, " ")
	if word == "" || strings.ToLower(word) != word || strings.ContainsFunc(word, func(r rune) bool {
		return r < 'a' || r > 'z'
	}) {
		return s
	}

	return strings.ToUpper(s[:1]) + s[1:]
}

func cell(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "|", `\|`)
}

func cliPage(c *cobra.Command) string {
	var b strings.Builder

	label, order := strings.TrimPrefix(c.CommandPath(), c.Root().Name()+" "), ""
	if !c.HasParent() {
		label, order = "Overview", "\n  order: 0"
	}

	fmt.Fprintf(&b, "---\ntitle: %s\ndescription: %s\nsidebar:\n  label: %s%s\n---\n\n", c.CommandPath(),
		strconv.Quote(sentence(c.Short)), label, order)
	b.WriteString("<!-- Generated from lo's commands by `make docs-cli`. Change the command, not this file. -->\n\n")

	if c.Long != "" {
		b.WriteString(c.Long + "\n\n")
	} else {
		b.WriteString(sentence(c.Short) + "\n\n")
	}

	fmt.Fprintf(&b, "## Usage\n\n```sh\n%s\n```\n", c.UseLine())

	if len(c.Aliases) > 0 {
		fmt.Fprintf(&b, "\nAlias: `%s`.\n", strings.Join(c.Aliases, "`, `"))
	}

	if c.Example != "" {
		fmt.Fprintf(&b, "\n## Examples\n\n```sh\n%s\n```\n", strings.TrimRight(c.Example, "\n"))
	}

	flagTable(&b, "Options", c.LocalNonPersistentFlags())

	if !c.HasParent() {
		flagTable(&b, "Options of all commands", c.PersistentFlags())
	}

	subcommands(&b, c)

	if c.HasParent() {
		fmt.Fprintf(&b, "\n## See also\n\n- %s\n", link(c.Parent()))
	}

	return b.String()
}

func flagTable(b *strings.Builder, title string, flags *pflag.FlagSet) {
	var rows []string

	flags.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" {
			return
		}

		name, usage := pflag.UnquoteUsage(f)

		option := "--" + f.Name
		if f.Shorthand != "" {
			option = "-" + f.Shorthand + ", " + option
		}

		if name != "" {
			option += " " + strings.Replace(name, "stringArray", "strings", 1)
		}

		text := sentence(capitalize(cell(usage)))
		if !slices.Contains([]string{"", "false", "0", "[]", "0s"}, f.DefValue) {
			text += fmt.Sprintf(" Default: `%s`.", f.DefValue)
		}

		rows = append(rows, fmt.Sprintf("| `%s` | %s |", option, text))
	})

	if len(rows) == 0 {
		return
	}

	fmt.Fprintf(b, "\n## %s\n\n| Option | Description |\n| --- | --- |\n%s\n", title, strings.Join(rows, "\n"))
}

func subcommands(b *strings.Builder, c *cobra.Command) {
	var rows []string

	for _, sub := range c.Commands() {
		if documented(sub) {
			rows = append(rows, fmt.Sprintf("| %s | %s |", link(sub), sentence(cell(sub.Short))))
		}
	}

	if len(rows) == 0 {
		return
	}

	fmt.Fprintf(b, "\n## Commands\n\n| Command | Description |\n| --- | --- |\n%s\n", strings.Join(rows, "\n"))
}

func readPages(t *testing.T) map[string]string {
	t.Helper()

	names, err := filepath.Glob(filepath.Join(cliDocs, "*.md"))
	if err != nil {
		t.Fatal(err)
	}

	pages := map[string]string{}

	for _, name := range names {
		data, readErr := os.ReadFile(name)
		if readErr != nil {
			t.Fatal(readErr)
		}

		pages[filepath.Base(name)] = string(data)
	}

	return pages
}

func writePages(t *testing.T, pages map[string]string) {
	t.Helper()

	for name := range readPages(t) {
		if err := os.Remove(filepath.Join(cliDocs, name)); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(cliDocs, 0o755); err != nil {
		t.Fatal(err)
	}

	for name, page := range pages {
		if err := os.WriteFile(filepath.Join(cliDocs, name), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
