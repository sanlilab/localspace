package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Relocation is what [Relocate] moved from ~/.config/localspace into the home: From and To are the two directories;
// Kept are the entries it left in From because To has one of the same name.
type Relocation struct {
	From, To string
	Kept     []string
}

// defaultLocations reports whether localspace uses its default directories: neither LOCALSPACE_HOME nor
// XDG_CONFIG_HOME is set. Only then does the configuration move, so a test's or a demo's directories never touch the
// user's own.
func defaultLocations() bool {
	return os.Getenv("LOCALSPACE_HOME") == "" && os.Getenv("XDG_CONFIG_HOME") == ""
}

// Relocate moves config.yaml, the templates and every other entry of ~/.config/localspace into the home, where the
// configuration now lives, and rewrites the old directory in config.yaml. It moves nothing over an entry the home
// has, and nothing when the default directories are not in use; moved is false when it moved nothing.
func Relocate() (Relocation, bool, error) {
	if !defaultLocations() {
		return Relocation{}, false, nil
	}

	from, err := legacyDir()
	if err != nil {
		return Relocation{}, false, err
	}

	entries, err := os.ReadDir(from)
	if errors.Is(err, fs.ErrNotExist) {
		return Relocation{}, false, nil
	}

	if err != nil {
		return Relocation{}, false, fmt.Errorf("read %s: %w", from, err)
	}

	to, err := Home()
	if err != nil {
		return Relocation{}, false, err
	}

	if err = makeHome(to); err != nil {
		return Relocation{}, false, err
	}

	r, moved := Relocation{From: from, To: to}, false

	for _, e := range entries {
		src, dst := filepath.Join(from, e.Name()), filepath.Join(to, e.Name())

		switch {
		case strings.HasSuffix(e.Name(), ".lock"):
			_ = os.Remove(src)
		case exists(dst):
			r.Kept = append(r.Kept, e.Name())
		default:
			// Another lo starting at the same moment may have moved it already.
			if err = os.Rename(src, dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return r, moved, fmt.Errorf("move %s to %s: %w", src, dst, err)
			}

			moved = true
		}
	}

	_ = os.Remove(from)

	if moved {
		err = rewritePaths(filepath.Join(to, fileName), from, to)
	}

	return r, moved, err
}

// rewritePaths replaces the directory from with to in the settings file at file, written as an absolute path or
// under ~/, so template directories listed there follow the move.
func rewritePaths(file, from, to string) error {
	src, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}

	out := strings.ReplaceAll(string(src), from, to)
	out = strings.ReplaceAll(out, "~/.config/localspace", "~/.localspace")

	if out == string(src) {
		return nil
	}

	info, err := os.Stat(file)
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}

	//nolint:gosec // file is this user's settings file in the home, not a path from input
	if err = os.WriteFile(file, []byte(out), info.Mode().Perm()); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}

	return nil
}

// MovedTemplates is the templates directory the configuration had before [Relocate] moved it, and the one it has
// now; ok is false unless it moved, which leaves no templates directory behind.
func MovedTemplates() (string, string, bool) {
	from, err := legacyDir()
	if err != nil || !defaultLocations() || exists(filepath.Join(from, templatesDir)) {
		return "", "", false
	}

	to, err := Home()
	if err != nil {
		return "", "", false
	}

	return filepath.Join(from, templatesDir), filepath.Join(to, templatesDir), true
}

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
