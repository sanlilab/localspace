// Package file is the built-in secret store: one file per secret under ~/.localspace/secrets, readable by the user
// only.
package file

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the store is provided under.
const ServiceName = "secret.file"

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// Module plugs the store into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the store and its doctor check.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamed(r.Injector(), ServiceName, func(do.Injector) (contract.Secret, error) {
		home, err := config.Home()
		if err != nil {
			return nil, err
		}

		return Store{dir: filepath.Join(home, "secrets")}, nil
	})

	r.Check("permissions", func(context.Context, do.Injector) error {
		home, err := config.Home()
		if err != nil {
			return err
		}

		dir := filepath.Join(home, "secrets")

		info, err := os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read %s: %w", dir, err)
		}

		if info.Mode().Perm() != dirMode {
			return fmt.Errorf("%s is %o; run chmod 700 %s", dir, info.Mode().Perm(), dir)
		}

		return nil
	})

	return nil
}

// Store keeps each secret in a file named by its path.
type Store struct {
	dir string
}

func (s Store) file(path string) (string, error) {
	if path == "" || !filepath.IsLocal(path) {
		return "", contract.Errorf(contract.Invalid, "secret path %q must be relative, such as strapi/app_keys", path)
	}

	return filepath.Join(s.dir, path), nil
}

// Resolve implements [contract.Secret].
func (s Store) Resolve(_ context.Context, path string) (string, error) {
	file, err := s.file(path)
	if err != nil {
		return "", err
	}

	value, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", contract.Errorf(contract.NotFound, "secret %s is not set; run lo secret set %s", path, path)
	}

	if err != nil {
		return "", fmt.Errorf("read secret %s: %w", path, err)
	}

	return strings.TrimSuffix(string(value), "\n"), nil
}

// Set implements [contract.Secret].
func (s Store) Set(_ context.Context, path, value string) error {
	file, err := s.file(path)
	if err != nil {
		return err
	}

	if err = os.MkdirAll(filepath.Dir(file), dirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(file), err)
	}

	if err = os.Chmod(s.dir, dirMode); err != nil {
		return fmt.Errorf("protect %s: %w", s.dir, err)
	}

	if err = os.WriteFile(file, []byte(value), fileMode); err != nil {
		return fmt.Errorf("write secret %s: %w", path, err)
	}

	return nil
}

// List implements [contract.Secret].
func (s Store) List(context.Context) ([]string, error) {
	paths := []string{}

	err := filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return fs.SkipAll
		}

		if err != nil || d.IsDir() {
			return err
		}

		rel, relErr := filepath.Rel(s.dir, p)
		if relErr != nil {
			return fmt.Errorf("list secrets: %w", relErr)
		}

		paths = append(paths, filepath.ToSlash(rel))

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	return paths, nil
}
