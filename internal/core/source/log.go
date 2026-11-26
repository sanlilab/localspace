package source

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

// unitSep separates the fields of one commit in git log's output.
const unitSep = "\x1f"

// Log returns up to limit commits reachable from rev in the repository or worktree at dir, newest first.
func Log(ctx context.Context, dir, rev string, limit int) ([]contract.Commit, error) {
	lines, err := (repoGit{dir: dir}).lines(ctx, "log", "-n", strconv.Itoa(limit),
		"--format=%H"+unitSep+"%an"+unitSep+"%aI"+unitSep+"%s", rev, "--")
	if err != nil {
		return nil, fmt.Errorf("read the history of %s: %w", dir, err)
	}

	commits := make([]contract.Commit, 0, len(lines))

	for _, l := range lines {
		f := strings.SplitN(l, unitSep, 4) //nolint:mnd // sha, author, date, subject
		if len(f) != 4 {                   //nolint:mnd // see above
			continue
		}

		at, _ := time.Parse(time.RFC3339, f[2])
		commits = append(commits, contract.Commit{SHA: f[0], Author: f[1], At: at.UTC(), Subject: f[3]})
	}

	return commits, nil
}
