package source

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

// maxPatch is how much of a commit's patch Show returns; a larger one is cut there, as a page cannot show more.
const maxPatch = 256 << 10

// shaPattern is an abbreviated or full commit hash; anything else never reaches git, so it cannot be an option.
var shaPattern = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// Show returns the commit sha of the repository or worktree at dir: its message, its changed files and its patch.
func Show(ctx context.Context, dir, sha string) (contract.CommitDetail, error) {
	if !shaPattern.MatchString(sha) {
		return contract.CommitDetail{}, contract.Errorf(contract.Invalid, "%q is not a commit hash", sha)
	}

	g := repoGit{dir: dir}

	head, err := g.run(ctx, "show", "-s",
		"--format=%H"+unitSep+"%an"+unitSep+"%aI"+unitSep+"%s"+unitSep+"%b", sha+"^{commit}", "--")
	if err != nil {
		return contract.CommitDetail{}, contract.Errorf(contract.NotFound, "no commit %s in %s", sha, dir)
	}

	f := strings.SplitN(head, unitSep, 5) //nolint:mnd // sha, author, date, subject, body
	if len(f) != 5 {                      //nolint:mnd // see above
		return contract.CommitDetail{}, fmt.Errorf("read commit %s: unexpected git output", sha)
	}

	at, _ := time.Parse(time.RFC3339, f[2])
	d := contract.CommitDetail{
		SHA: f[0], Author: f[1], At: at.UTC(), Subject: f[3],
		Body: strings.TrimSpace(f[4]), Files: []contract.ChangedFile{},
	}

	stats, err := g.lines(ctx, "show", "--numstat", "--format=", d.SHA, "--")
	if err != nil {
		return d, fmt.Errorf("read the files of %s: %w", sha, err)
	}

	for _, l := range stats {
		d.Files = append(d.Files, changedFile(l))
	}

	if d.Patch, err = g.run(ctx, "show", "--format=", "--patch", d.SHA, "--"); err != nil {
		return d, fmt.Errorf("read the patch of %s: %w", sha, err)
	}

	if len(d.Patch) > maxPatch {
		d.Patch, d.Truncated = d.Patch[:maxPatch], true
	}

	return d, nil
}

// changedFile parses one `git show --numstat` line: added, deleted and path, "-" counts for a binary file.
func changedFile(line string) contract.ChangedFile {
	f := strings.SplitN(line, "\t", 3) //nolint:mnd // added, deleted, path
	if len(f) != 3 {                   //nolint:mnd // see above
		return contract.ChangedFile{Path: line}
	}

	added, addErr := strconv.Atoi(f[0])
	deleted, delErr := strconv.Atoi(f[1])

	return contract.ChangedFile{Path: f[2], Added: added, Deleted: deleted, Binary: addErr != nil || delErr != nil}
}
