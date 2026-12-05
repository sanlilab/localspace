package autostart

import (
	"strings"
	"testing"
)

// A home that LOCALSPACE_HOME names gets a service of its own, so a test home never replaces the service of the real
// one, and two test homes do not replace each other.
func TestATestHomeHasItsOwnServiceName(t *testing.T) {
	t.Parallel()

	plain, a, b := name(
		label,
		".",
		Spec{},
	), name(
		label,
		".",
		Spec{Home: "/tmp/a"},
	), name(
		label,
		".",
		Spec{Home: "/tmp/b"},
	)

	if plain != label || a == plain || a == b || !strings.HasPrefix(a, label+".") {
		t.Errorf("names %q, %q and %q: want the plain label, and one other for each home", plain, a, b)
	}
}

// The agent runs the lo that was given with the environment of the home, and the file escapes what XML escapes.
func TestPlistKeepsTheHomeAndEscapesPaths(t *testing.T) {
	t.Parallel()

	plist := Plist(
		"dev.example",
		Spec{Exe: "/Apps & Tools/lo", Home: "/tmp/h", Path: "/usr/bin", Log: "/tmp/h/logs/supervise.log"},
	)

	for _, want := range []string{
		"<string>/Apps &amp; Tools/lo</string>\n\t\t<string>supervise</string>",
		"<key>LOCALSPACE_HOME</key>\n\t\t<string>/tmp/h</string>",
		"<key>PATH</key>",
		"<key>StandardErrorPath</key>\n\t<string>/tmp/h/logs/supervise.log</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("the plist lacks %q:\n%s", want, plist)
		}
	}

	if strings.Contains(plist, "XDG_CONFIG_HOME") {
		t.Errorf("the plist sets XDG_CONFIG_HOME, which was not set:\n%s", plist)
	}
}
