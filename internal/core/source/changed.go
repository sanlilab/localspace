package source

import (
	"context"
	"fmt"
	"path"
	"strings"
)

// Changed lists the paths that differ between two commits of the repository at repoDir.
func Changed(ctx context.Context, repoDir, from, to string) ([]string, error) {
	if from == "" || from == to {
		return nil, nil
	}

	lines, err := (repoGit{dir: repoDir}).lines(ctx, "diff", "--name-only", from, to)
	if err != nil {
		return nil, fmt.Errorf("compare %.7s and %.7s: %w", from, to, err)
	}

	return lines, nil
}

// Head is the commit checked out at path.
func Head(ctx context.Context, path string) (string, error) {
	return (repoGit{dir: path}).run(ctx, "rev-parse", "HEAD")
}

// TouchesMigrations reports whether any path is a migration: under a directory named migrations or migrate, or
// a .sql file.
func TouchesMigrations(paths []string) bool {
	for _, p := range paths {
		if strings.HasSuffix(p, ".sql") {
			return true
		}

		for segment := range strings.SplitSeq(path.Dir(p), "/") {
			if segment == "migrations" || segment == "migrate" {
				return true
			}
		}
	}

	return false
}
