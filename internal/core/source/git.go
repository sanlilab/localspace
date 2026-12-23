package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// GitEnv is lo's environment for a git command that names its repository with -C, with extra added: without the
// variables that tie git to another repository, so that lo, or a test, run by a git hook works on the repository it
// names.
func GitEnv(extra ...string) []string {
	// The variables of `git rev-parse --local-env-vars` that tie git to one repository. A git hook sets GIT_DIR for
	// its own, and one of them inherited wins over -C. The config variables of that list stay: a user may configure
	// git through them.
	repoVars := []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE",
		"GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX",
	}

	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")

		return slices.Contains(repoVars, name)
	})

	return append(env, extra...)
}

// repoGit runs the user's own git in one repository, so their config, credentials and hooks apply as usual.
type repoGit struct {
	dir string
}

// gitError is a git command that failed, with what git said on standard error.
type gitError struct {
	args     []string
	exitCode int
	stderr   string
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git %s: %s", strings.Join(e.args, " "), e.stderr)
}

// run returns git's trimmed standard output, or a *gitError.
func (g repoGit) run(ctx context.Context, args ...string) (string, error) {
	return output(g.command(ctx, args...), args)
}

// command is git with args.
// Arguments are passed to git directly, never through a shell, and user input only reaches git inside a ref name
// (refs/heads/<branch>) or as the -C directory, so it cannot become an option.
func (g repoGit) command(ctx context.Context, args ...string) *exec.Cmd {
	//nolint:gosec // G204: see above; the command is always git.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", g.dir}, args...)...)
	// Never wait for a password prompt: lo runs unattended, often under agents.
	cmd.Env = GitEnv("GIT_TERMINAL_PROMPT=0")

	return cmd
}

// output runs cmd, which is git with args, and returns its trimmed standard output, or a *gitError.
func output(cmd *exec.Cmd, args []string) (string, error) {
	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()
	if err == nil {
		return strings.TrimSpace(stdout.String()), nil
	}

	gerr := &gitError{args: args, exitCode: -1, stderr: strings.TrimSpace(stderr.String())}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		gerr.exitCode = exitErr.ExitCode()
	}

	if gerr.stderr == "" {
		gerr.stderr = err.Error()
	}

	return "", gerr
}

// lines runs git and splits its output into lines.
func (g repoGit) lines(ctx context.Context, args ...string) ([]string, error) {
	out, err := g.run(ctx, args...)
	if err != nil || out == "" {
		return nil, err
	}

	return strings.Split(out, "\n"), nil
}

// hasRef reports whether the full ref name (refs/heads/x, refs/remotes/origin/x) exists.
func (g repoGit) hasRef(ctx context.Context, ref string) (bool, error) {
	_, err := g.run(ctx, "show-ref", "--verify", "--quiet", ref)

	var gerr *gitError

	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &gerr) && gerr.exitCode == 1:
		return false, nil
	default:
		return false, err
	}
}

// worktreeOf returns the path of the worktree that has branch checked out, or "".
func (g repoGit) worktreeOf(ctx context.Context, branch string) (string, error) {
	lines, err := g.lines(ctx, worktreeCmd, "list", "--porcelain")
	if err != nil {
		return "", err
	}

	var path string

	for _, line := range lines {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			path = p
		}

		if line == "branch refs/heads/"+branch {
			return path, nil
		}
	}

	return "", nil
}
