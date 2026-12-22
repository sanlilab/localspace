// Package require checks what a service that runs on the host needs this machine to have: a program, a system
// library, or whatever a command says. It is the only place that reads versions and compares them.
package require

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// versionTimeout is how long a program has to tell its version.
const versionTimeout = 5 * time.Second

var (
	versionPattern    = regexp.MustCompile(`\d+(?:\.\d+){0,2}`)
	constraintPattern = regexp.MustCompile(`^(>=|<=|>|<|=|~)?\s*(\d+(?:\.\d+){0,2})$`)
)

// Spec is one prerequisite, as the template writes it: exactly one of Bin, Lib and Check.
//
//	requires:
//	  - bin: python3
//	    version: ">=3.11"
//	  - lib: libpq
//	  - check: pg_config --version
//	    hint: brew install libpq
type Spec struct {
	// Bin is a program on PATH.
	Bin string `yaml:"bin"`
	// Lib is a system library that pkg-config knows.
	Lib string `yaml:"lib"`
	// Check is a shell command that exits 0 when the prerequisite is met.
	Check string `yaml:"check"`
	// Version limits the version of Bin or Lib: an operator, one of >=, >, <=, <, = and ~ (the same minor), then
	// x, x.y or x.y.z. Without an operator it means =.
	Version string `yaml:"version"`
	// Hint tells how to meet the prerequisite; it is shown when the check fails.
	Hint string `yaml:"hint"`
}

// Problem is what is wrong with the spec s as written, or "".
func (s Spec) Problem() string {
	set := 0

	for _, v := range []string{s.Bin, s.Lib, s.Check} {
		if v != "" {
			set++
		}
	}

	switch {
	case set != 1:
		return "a requirement is a bin, a lib or a check: exactly one of them"
	case s.Version != "" && s.Check != "":
		return "version goes with a bin or a lib, not a check"
	case s.Version != "":
		if _, err := parse(s.Version); err != nil {
			return err.Error()
		}
	}

	return ""
}

// name is what s asks for, as a message names it.
func (s Spec) name() string {
	return cmp.Or(s.Bin, s.Lib, s.Check)
}

// Merge is the requirements of a service: implicit, which discovery found, with explicit, which the template
// writes. An explicit bin replaces the implicit one of the same name.
func Merge(explicit, implicit []Spec) []Spec {
	out := slices.DeleteFunc(slices.Clone(implicit), func(s Spec) bool {
		return slices.ContainsFunc(explicit, func(e Spec) bool { return e.Bin != "" && e.Bin == s.Bin })
	})

	return append(out, explicit...)
}

// Check tests each requirement at the same time, running commands in dir, and returns what is missing, one line
// each, in the order of specs; none when this machine has all of them.
func Check(ctx context.Context, dir string, specs []Spec) []string {
	return slices.DeleteFunc(Each(ctx, dir, specs), func(p string) bool { return p == "" })
}

// Each is [Check] with a line for every one of specs, empty for one that this machine has.
func Each(ctx context.Context, dir string, specs []Spec) []string {
	problems := make([]string, len(specs))

	var wg sync.WaitGroup

	for i, s := range specs {
		wg.Go(func() { problems[i] = check(ctx, dir, s) })
	}

	wg.Wait()

	return problems
}

// check is what is missing of s, as a line with its hint, or "".
func check(ctx context.Context, dir string, s Spec) string {
	var problem string

	switch {
	case s.Bin != "":
		problem = checkBin(ctx, s)
	case s.Lib != "":
		problem = checkLib(ctx, s)
	default:
		problem = checkCommand(ctx, dir, s)
	}

	if problem == "" {
		return ""
	}

	if hint := hintOf(s); hint != "" {
		return problem + "; " + hint
	}

	return problem
}

func checkBin(ctx context.Context, s Spec) string {
	path, err := exec.LookPath(s.Bin)
	if err != nil {
		return s.Bin + " is not installed"
	}

	if s.Version == "" {
		return ""
	}

	out, _ := output(ctx, path, versionArgs(s.Bin)...)

	return versionProblem(s, out)
}

func checkLib(ctx context.Context, s Spec) string {
	if _, err := exec.LookPath("pkg-config"); err != nil {
		return "pkg-config is not installed, so " + s.Lib + " cannot be checked"
	}

	out, err := output(ctx, "pkg-config", "--modversion", s.Lib)
	if err != nil {
		return s.Lib + " is not installed: pkg-config does not find it"
	}

	if s.Version == "" {
		return ""
	}

	return versionProblem(s, out)
}

func checkCommand(ctx context.Context, dir string, s Spec) string {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", s.Check) //nolint:gosec // G204: the template's check command.
	cmd.Dir = dir

	if err := cmd.Run(); err != nil {
		return "check failed: " + s.Check
	}

	return ""
}

// output runs a program and returns its output, standard output and error together, within [versionTimeout].
func output(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()

	return string(out), err
}

// versionProblem is what is wrong with the version that out, the output of a program or library, tells, or "".
func versionProblem(s Spec, out string) string {
	have := versionPattern.FindString(out)
	if have == "" {
		return fmt.Sprintf("%s tells no version to compare with %s", s.name(), s.Version)
	}

	ok, err := Satisfies(have, s.Version)

	switch {
	case err != nil:
		return err.Error()
	case !ok:
		return fmt.Sprintf("%s is %s, and the template needs %s", s.name(), have, s.Version)
	}

	return ""
}

// Version is the version that the program bin, a name or a path, tells; empty when it is not there or tells none.
func Version(ctx context.Context, bin string) string {
	path, err := exec.LookPath(bin)
	if err != nil {
		return ""
	}

	out, _ := output(ctx, path, versionArgs(bin)...)

	return versionPattern.FindString(out)
}

// versionArgs ask the program bin for its version: only go gives it to a command and not to a flag.
func versionArgs(bin string) []string {
	if bin == "go" {
		return []string{"version"}
	}

	return []string{"--version"}
}

// hintOf is how to meet s: its hint, else what its kind suggests.
func hintOf(s Spec) string {
	switch {
	case s.Hint != "":
		return s.Hint
	case s.Bin != "" && s.Version != "":
		return "install " + s.Bin + " " + describe(s.Version)
	case s.Bin != "":
		return "install " + s.Bin
	case s.Lib != "":
		return "install " + s.Lib + " so that pkg-config finds it"
	}

	return ""
}

// describe writes a constraint for a hint: 3.11 or newer for >=3.11.
func describe(constraint string) string {
	c, err := parse(constraint)
	if err != nil {
		return constraint
	}

	if c.op == ">=" {
		return c.text + " or newer"
	}

	return constraint
}

// constraint is a parsed version constraint.
type constraint struct {
	op    string
	text  string
	parts []int
}

func parse(text string) (constraint, error) {
	m := constraintPattern.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return constraint{}, fmt.Errorf("version %q is not a constraint such as >=3.11, <4, =3.11.2 or ~3.11", text)
	}

	return constraint{op: cmp.Or(m[1], "="), text: m[2], parts: numbers(m[2])}, nil
}

// numbers are the parts of version, such as 3.11.4.
func numbers(version string) []int {
	var out []int

	for part := range strings.SplitSeq(version, ".") {
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}

	return out
}

// Satisfies reports whether have, a version such as 3.11.4, meets cons, a constraint. A constraint compares the
// parts it writes: 3.11.4 is =3.11, and is not >3.11, because it is not past the 3.11 series.
func Satisfies(have, cons string) (bool, error) {
	c, err := parse(cons)
	if err != nil {
		return false, err
	}

	got := numbers(have)

	// What the constraint compares with: have as long as the constraint, padded with zeros.
	cut := func(n int) []int {
		out := make([]int, n)
		copy(out, got)

		return out
	}

	switch c.op {
	case ">=":
		return slices.Compare(cut(len(c.parts)), c.parts) >= 0, nil
	case ">":
		return slices.Compare(cut(len(c.parts)), c.parts) > 0, nil
	case "<=":
		return slices.Compare(cut(len(c.parts)), c.parts) <= 0, nil
	case "<":
		return slices.Compare(cut(len(c.parts)), c.parts) < 0, nil
	case "~":
		series := min(len(c.parts), 2) //nolint:mnd // major and minor.

		return slices.Equal(cut(series), c.parts[:series]) && slices.Compare(cut(len(c.parts)), c.parts) >= 0, nil
	}

	return slices.Equal(cut(len(c.parts)), c.parts), nil
}
