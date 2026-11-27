// Package desktop opens a directory in the apps of the machine lo runs on: editors, JetBrains IDEs, the file
// manager and terminals. It finds the apps that are installed and suggests the IDE that fits a service's framework.
package desktop

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
)

// Kinds of apps, in the order a menu lists them.
const (
	KindEditor   = "editor"
	KindIDE      = "ide"
	KindFiles    = "files"
	KindTerminal = "terminal"
)

const (
	intellij = "intellij"
	darwin   = "darwin"
)

// app is one app lo can open a directory in: its macOS bundles, first found wins, and its command elsewhere, which
// is its ID unless command says otherwise.
type app struct {
	id, name, kind string
	bundles        []string
	command        string
}

func catalog() []app {
	return []app{
		{id: "vscode", name: "VS Code", kind: KindEditor, bundles: []string{"Visual Studio Code"}, command: "code"},
		{id: "cursor", name: "Cursor", kind: KindEditor, bundles: []string{"Cursor"}},
		{id: "zed", name: "Zed", kind: KindEditor, bundles: []string{"Zed"}},
		{id: "webstorm", name: "WebStorm", kind: KindIDE, bundles: []string{"WebStorm"}},
		{id: "phpstorm", name: "PhpStorm", kind: KindIDE, bundles: []string{"PhpStorm"}},
		{id: "goland", name: "GoLand", kind: KindIDE, bundles: []string{"GoLand"}},
		{
			id: "pycharm", name: "PyCharm", kind: KindIDE,
			bundles: []string{"PyCharm", "PyCharm Professional Edition", "PyCharm Community Edition", "PyCharm CE"},
		},
		{id: "rubymine", name: "RubyMine", kind: KindIDE, bundles: []string{"RubyMine"}},
		{id: "rustrover", name: "RustRover", kind: KindIDE, bundles: []string{"RustRover"}},
		{
			id:      intellij,
			name:    "IntelliJ IDEA",
			kind:    KindIDE,
			command: "idea",
			bundles: []string{
				"IntelliJ IDEA",
				"IntelliJ IDEA Ultimate",
				"IntelliJ IDEA CE",
				"IntelliJ IDEA Community Edition",
			},
		},
		{id: "finder", name: "Finder", kind: KindFiles, bundles: []string{"Finder"}},
		{id: "files", name: "Files", kind: KindFiles, command: "xdg-open"},
		{id: "terminal", name: "Terminal", kind: KindTerminal, bundles: []string{"Terminal"}},
		{id: "iterm", name: "iTerm", kind: KindTerminal, bundles: []string{"iTerm"}},
		{id: "ghostty", name: "Ghostty", kind: KindTerminal, bundles: []string{"Ghostty"}},
		{id: "warp", name: "Warp", kind: KindTerminal, bundles: []string{"Warp"}},
	}
}

// ideFor is the JetBrains IDE made for a framework; IntelliJ IDEA opens the rest.
func ideFor(framework string) string {
	switch framework {
	case discover.NestJS, discover.Next, discover.Nuxt, discover.Strapi, discover.SvelteKit, discover.Astro,
		discover.Vite, discover.Express, discover.Fastify, discover.Node, discover.Deno, discover.Bun:
		return "webstorm"
	case discover.Go:
		return "goland"
	case discover.FastAPI, discover.Django, discover.Flask, discover.Python:
		return "pycharm"
	case discover.Rails, discover.Ruby:
		return "rubymine"
	case discover.Rust:
		return "rustrover"
	case discover.Laravel, discover.PHP:
		return "phpstorm"
	default:
		return intellij
	}
}

// Installed lists the apps on this machine, editors first, with the JetBrains IDE that fits framework suggested:
// its own IDE when installed, else IntelliJ IDEA.
func Installed(framework string) []contract.Editor {
	var found []contract.Editor

	for _, a := range catalog() {
		if locate(a) != "" {
			found = append(found, contract.Editor{ID: a.id, Name: a.name, Kind: a.kind})
		}
	}

	suggest := ideFor(framework)
	if !slices.ContainsFunc(found, func(e contract.Editor) bool { return e.ID == suggest }) {
		suggest = intellij
	}

	for i := range found {
		found[i].Suggested = found[i].ID == suggest
	}

	return found
}

// Open opens dir in the app called id.
func Open(ctx context.Context, id, dir string) error {
	i := slices.IndexFunc(catalog(), func(a app) bool { return a.id == id })
	if i < 0 {
		return contract.Errorf(contract.Invalid, "lo knows no app %q", id)
	}

	a := catalog()[i]

	where := locate(a)
	if where == "" {
		return contract.Errorf(contract.NotFound, "%s is not installed", a.name)
	}

	if runtime.GOOS == darwin {
		if out, err := exec.CommandContext(ctx, "open", "-a", where, dir).CombinedOutput(); err != nil {
			return fmt.Errorf("open %s in %s: %w: %s", dir, a.name, err, out)
		}

		return nil
	}

	// A launcher such as an IDE's may run as long as the app does, so it is started and left to run on its own.
	cmd := exec.Command(where, dir) //nolint:noctx // it outlives the request on purpose
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open %s in %s: %w", dir, a.name, err)
	}

	return cmd.Process.Release()
}

// locate is where an app is: its bundle on macOS, its command elsewhere; "" when it is not installed.
func locate(a app) string {
	if runtime.GOOS != darwin {
		path, err := exec.LookPath(cmp.Or(a.command, a.id))
		if err != nil {
			return ""
		}

		return path
	}

	home, _ := os.UserHomeDir()
	roots := []string{
		"/Applications", filepath.Join(home, "Applications"), "/System/Applications/Utilities",
		"/System/Library/CoreServices",
	}

	for _, b := range a.bundles {
		for _, root := range roots {
			if path := filepath.Join(root, b+".app"); exists(path) {
				return path
			}
		}
	}

	return ""
}

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
