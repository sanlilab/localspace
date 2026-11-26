// Package loghistory keeps the log of each earlier run of a unit, one file per run named by when the run started:
// <root>/<workspace>/history/<unit>/<run>.log. A service that crashes and is started again keeps
// what it printed before.
package loghistory

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

// idLayout names a run by its start time, which sorts as text.
const idLayout = "20060102T150405Z"

const (
	dirMode  = 0o700
	fileMode = 0o600
	ext      = ".log"
)

// Store is the history under Root, keeping at most Keep runs per unit.
type Store struct {
	Root string
	Keep int
}

func (s Store) dir(workspace, unit string) string {
	return filepath.Join(s.Root, workspace, "history", unit)
}

// Archive stores the log of one finished run, which write produces, and drops the oldest runs beyond Keep. A run
// that printed nothing is not kept.
func (s Store) Archive(workspace, unit string, started time.Time, write func(io.Writer) error) error {
	dir := s.dir(workspace, unit)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	path := filepath.Join(dir, started.UTC().Format(idLayout)+ext)

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fileMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}

	err = write(f)
	err = errors.Join(err, f.Close())

	if info, statErr := os.Stat(path); err != nil || statErr != nil || info.Size() == 0 {
		_ = os.Remove(path)

		return err
	}

	return s.prune(workspace, unit)
}

func (s Store) prune(workspace, unit string) error {
	runs, err := s.List(workspace, unit)
	if err != nil || len(runs) <= s.Keep {
		return err
	}

	ids := make([]string, 0, len(runs)-s.Keep)
	for _, r := range runs[s.Keep:] {
		ids = append(ids, r.ID)
	}

	_, err = s.Remove(workspace, unit, ids)

	return err
}

// List returns the unit's kept runs, newest first.
func (s Store) List(workspace, unit string) ([]contract.LogRun, error) {
	entries, err := os.ReadDir(s.dir(workspace, unit))
	if errors.Is(err, fs.ErrNotExist) {
		return []contract.LogRun{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read the log history of %s: %w", unit, err)
	}

	runs := []contract.LogRun{}

	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ext)
		started, parseErr := time.Parse(idLayout, id)

		info, infoErr := e.Info()
		if !ok || parseErr != nil || infoErr != nil {
			continue
		}

		runs = append(
			runs,
			contract.LogRun{ID: id, StartedAt: started, EndedAt: info.ModTime().UTC(), Size: info.Size()},
		)
	}

	slices.SortFunc(runs, func(a, b contract.LogRun) int { return strings.Compare(b.ID, a.ID) })

	return runs, nil
}

// Open opens one run's log; an ID that is not a run's refuses.
func (s Store) Open(workspace, unit, id string) (*os.File, error) {
	if _, err := time.Parse(idLayout, id); err != nil {
		return nil, contract.Errorf(contract.NotFound, "%s has no run %s", unit, id)
	}

	f, err := os.Open(filepath.Join(s.dir(workspace, unit), id+ext))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, contract.Errorf(contract.NotFound, "%s has no run %s", unit, id)
	}

	if err != nil {
		return nil, fmt.Errorf("open run %s of %s: %w", id, unit, err)
	}

	return f, nil
}

// Remove deletes the given runs, every run when ids is empty, and returns how many it deleted.
func (s Store) Remove(workspace, unit string, ids []string) (int, error) {
	if len(ids) == 0 {
		runs, err := s.List(workspace, unit)
		if err != nil {
			return 0, err
		}

		for _, r := range runs {
			ids = append(ids, r.ID)
		}
	}

	removed := 0

	for _, id := range ids {
		if _, err := time.Parse(idLayout, id); err != nil {
			return removed, contract.Errorf(contract.NotFound, "%s has no run %s", unit, id)
		}

		err := os.Remove(filepath.Join(s.dir(workspace, unit), id+ext))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return removed, fmt.Errorf("remove run %s of %s: %w", id, unit, err)
		}

		removed++
	}

	return removed, nil
}

// RunID names a run started at started.
func RunID(started time.Time) string {
	return started.UTC().Format(idLayout)
}
