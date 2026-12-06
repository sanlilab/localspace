package kernel_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/kernel"
)

type module struct {
	name     string
	register func(r *kernel.Registrar)
}

func (m module) Name() string { return m.name }

func (m module) Register(r *kernel.Registrar) error {
	m.register(r)

	return nil
}

type container struct{ stopped bool }

func (c *container) Shutdown(context.Context) error {
	c.stopped = true

	return nil
}

func run(t *testing.T, modules []kernel.Module, args ...string) (int, string, string) {
	t.Helper()

	var out, errOut bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdout: &out, Stderr: &errOut}, modules...)
	if err != nil {
		t.Fatal(err)
	}

	return k.Run(t.Context(), args), out.String(), errOut.String()
}

// refusal is a module error with a stable code, as the core's errors will be.
type refusal struct{ code, msg string }

func (r refusal) Error() string     { return r.msg }
func (r refusal) ErrorCode() string { return r.code }

// Agents run commands with --json and parse stdout; a refusal must be JSON there too, with a code to branch on,
// while people still get the one-line reason on stderr.
func TestRefusalWithJSONIsJSONOnStdout(t *testing.T) {
	t.Parallel()

	core := module{name: "core", register: func(r *kernel.Registrar) {
		r.Command(&cobra.Command{Use: "rm", RunE: kernel.Handle(
			func(*cobra.Command, []string) (struct{}, error) {
				return struct{}{}, refusal{code: "conflict", msg: "shop-a has uncommitted work"}
			},
			func(io.Writer, struct{}) error { return nil },
		)})
	}}

	code, stdout, stderr := run(t, []kernel.Module{core}, "rm", "--json")

	var got struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal([]byte(stdout), &got); err != nil ||
		got.Error.Code != "conflict" || got.Error.Message != "shop-a has uncommitted work" {
		t.Errorf("stdout %q (%v)", stdout, err)
	}

	if code != 1 || stderr != "lo: shop-a has uncommitted work\n" {
		t.Errorf("got exit %d, stderr %q", code, stderr)
	}
}

// A command that fails halfway, such as `lo up` after starting one container, must not leave what it built running.
func TestFailedSubcommandStillShutsDownWhatItBuilt(t *testing.T) {
	t.Parallel()

	db := &container{}
	core := module{name: "core", register: func(r *kernel.Registrar) {
		do.ProvideNamed(r.Injector(), "db", func(do.Injector) (*container, error) { return db, nil })

		parent := &cobra.Command{Use: "db"}
		parent.AddCommand(&cobra.Command{Use: "reset", RunE: func(*cobra.Command, []string) error {
			if _, err := do.InvokeNamed[*container](r.Injector(), "db"); err != nil {
				return err
			}

			return errors.New("seed file missing")
		}})
		r.Command(parent)
	}}

	code, _, stderr := run(t, []kernel.Module{core}, "db", "reset")

	if code != 1 || stderr != "lo: seed file missing\n" {
		t.Errorf("got exit %d, stderr %q", code, stderr)
	}

	if !db.stopped {
		t.Error("db was not shut down")
	}
}

// Shells run `lo __complete` on every Tab; a completion that lists workspaces builds the core, and through it engine
// plugins, which must not be left running.
func TestCompletionShutsDownWhatItBuilt(t *testing.T) {
	t.Parallel()

	db := &container{}
	core := module{name: "core", register: func(r *kernel.Registrar) {
		do.ProvideNamed(r.Injector(), "db", func(do.Injector) (*container, error) { return db, nil })
		r.Command(&cobra.Command{
			Use: "up <workspace>",
			ValidArgsFunction: func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
				if _, err := do.InvokeNamed[*container](r.Injector(), "db"); err != nil {
					return nil, cobra.ShellCompDirectiveError
				}

				return []cobra.Completion{"shop-a"}, cobra.ShellCompDirectiveNoFileComp
			},
			RunE: func(*cobra.Command, []string) error { return nil },
		})
	}}

	code, stdout, _ := run(t, []kernel.Module{core}, cobra.ShellCompRequestCmd, "up", "")

	if code != 0 || stdout != "shop-a\n:4\n" {
		t.Errorf("got exit %d, stdout %q", code, stdout)
	}

	if !db.stopped {
		t.Error("db was not shut down")
	}
}

// Scripts tell a mistyped command line (exit 2, as Unix tools do) from a command that ran and failed (exit 1).
func TestUsageMistakeExitsTwoAndFailureOne(t *testing.T) {
	t.Parallel()

	core := module{name: "core", register: func(r *kernel.Registrar) {
		r.Command(
			&cobra.Command{Use: "up <workspace>", Args: cobra.ExactArgs(1), RunE: func(*cobra.Command, []string) error {
				return errors.New("port 3000 is taken")
			}},
		)
	}}

	for args, want := range map[string][]string{
		"unknown command": {"upp"},
		"unknown flag":    {"up", "shop-a", "--force"},
		"wrong arg count": {"up"},
		"run that failed": {"up", "shop-a"},
	} {
		wantCode := 2
		if args == "run that failed" {
			wantCode = 1
		}

		if code, _, stderr := run(t, []kernel.Module{core}, want...); code != wantCode {
			t.Errorf("%s: got exit %d, want %d (stderr %q)", args, code, wantCode, stderr)
		}
	}
}

// Cobra accepts two commands with the same name and silently runs one; a plugin adding `up` must fail loudly.
func TestCommandClaimedByTwoModulesIsRefused(t *testing.T) {
	t.Parallel()

	up := func(r *kernel.Registrar) { r.Command(&cobra.Command{Use: "up"}) }

	_, err := kernel.New(kernel.Options{}, module{"core", up}, module{"plugin.foo", up})
	if err == nil || err.Error() != `command "up" is added by both core and plugin.foo` {
		t.Fatalf("got %v", err)
	}
}

// A module whose commands come from outside lo, as the plugins' do, leaves out the ones lo already has, or lo would
// not start. What the kernel tells it must be every command lo ends up with besides that module's own: a name
// missing from it, such as one cobra adds, would let a plugin take it.
func TestAModuleLearnsTheCommandsLoAlreadyHas(t *testing.T) {
	t.Parallel()

	var (
		claimed kernel.Commands
		i       do.Injector
	)

	_, err := kernel.New(kernel.Options{},
		module{"core", func(r *kernel.Registrar) {
			r.Command(&cobra.Command{Use: "up <name>", Aliases: []string{"start"}})
		}},
		module{"last", func(r *kernel.Registrar) {
			claimed, i = r.Claimed(), r.Injector()
			r.Command(&cobra.Command{Use: "own"})
		}},
	)
	if err != nil {
		t.Fatal(err)
	}

	all, err := do.InvokeNamed[kernel.Commands](i, kernel.CommandsService)
	if err != nil {
		t.Fatal(err)
	}

	got := slices.Sorted(slices.Values(append(slices.Clone(claimed), "own")))
	if want := slices.Sorted(slices.Values(all)); !slices.Equal(got, want) {
		t.Fatalf("the last module was told lo has %v, but with its own command lo has %v", claimed, want)
	}
}

// Scripts and CI rely on `lo doctor` exiting non-zero when anything is wrong, and agents on --json giving one JSON
// document they can parse: the report, not the report followed by an error object. `lo template validate` works
// the same way.
func TestFailedReportExitsNonZeroWithOneJSONDocument(t *testing.T) {
	t.Parallel()

	docker := module{name: "engine.docker", register: func(r *kernel.Registrar) {
		r.Check("daemon", func(context.Context, do.Injector) error { return errors.New("not running") })
		r.Check("version", func(context.Context, do.Injector) error { return nil })
	}}

	code, stdout, stderr := run(t, []kernel.Module{docker}, "doctor", "--json")

	var checks []struct {
		OK bool `json:"ok"`
	}

	if err := json.Unmarshal([]byte(stdout), &checks); err != nil || len(checks) != 2 {
		t.Errorf("stdout %q (%v)", stdout, err)
	}

	if code != 1 || stderr != "lo: 1 of 2 checks failed\n" {
		t.Errorf("got exit %d, stderr %q", code, stderr)
	}
}
