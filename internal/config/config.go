// Package config reads the machine settings: what runs a template on this machine.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
)

// Settings are ~/.config/localspace/config.yaml.
type Settings struct {
	Engines   Engines                     `yaml:"engines"`
	Proxy     ProxySettings               `yaml:"proxy"`
	UI        UISettings                  `yaml:"ui"`
	Logs      LogSettings                 `yaml:"logs"`
	Secrets   string                      `yaml:"secrets"`
	Ports     string                      `yaml:"ports"`
	Templates []string                    `yaml:"templates"`
	Resources map[string]ResourceDefaults `yaml:"resources"`
}

// Engines choose what runs each kind of service.
type Engines struct {
	Container string `yaml:"container"`
	Process   string `yaml:"process"`
}

// ResourceDefaults choose how a resource kind is isolated per workspace.
type ResourceDefaults struct {
	Isolation string `yaml:"isolation"`
	Server    string `yaml:"server"`
}

// ProxySettings choose the proxy that serves public URLs and the ports it listens on.
type ProxySettings struct {
	Provider  string `yaml:"provider"`
	HTTPPort  int    `yaml:"http_port"`
	HTTPSPort int    `yaml:"https_port"`
}

// Proxy defaults.
const (
	DefaultProxy     = "caddy"
	DefaultHTTPPort  = 7080
	DefaultHTTPSPort = 7443
	DefaultUIPort    = 7090
	// DefaultLogRuns is how many earlier runs of each unit keep their log.
	DefaultLogRuns = 20
)

// UISettings choose where `lo ui serve` listens on 127.0.0.1.
type UISettings struct {
	Port int `yaml:"port"`
}

// LogSettings choose whether a unit's log is kept when it starts again, and for how many runs.
type LogSettings struct {
	// History is on unless set to false.
	History *bool `yaml:"history"`
	Keep    int   `yaml:"keep"`
}

// KeepsHistory reports whether earlier runs' logs are kept.
func (l LogSettings) KeepsHistory() bool {
	return l.History == nil || *l.History
}

const homeMode = 0o700

// Dir is the configuration directory: $XDG_CONFIG_HOME/localspace, or ~/.config/localspace.
func Dir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "localspace"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}

	return filepath.Join(home, ".config", "localspace"), nil
}

// Home is where localspace keeps what it creates and manages: $LOCALSPACE_HOME, or ~/.localspace.
func Home() (string, error) {
	if home := os.Getenv("LOCALSPACE_HOME"); home != "" {
		return home, nil
	}

	return defaultHome()
}

func defaultHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}

	return filepath.Join(home, ".localspace"), nil
}

// EnsureHome creates [Home], readable by the user only, and returns it.
func EnsureHome() (string, error) {
	home, err := Home()
	if err != nil {
		return "", err
	}

	if err = os.MkdirAll(home, homeMode); err != nil {
		return "", fmt.Errorf("create %s: %w", home, err)
	}

	return home, nil
}

// Load reads config.yaml from Dir. A missing file means the defaults; template directories default to
// Dir/templates, and a leading ~/ in them is the home directory.
func Load() (Settings, error) {
	dir, err := Dir()
	if err != nil {
		return Settings{}, err
	}

	file := filepath.Join(dir, "config.yaml")

	var s Settings

	src, err := os.ReadFile(file)

	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Settings{}, fmt.Errorf("read %s: %w", file, err)
	default:
		dec := yaml.NewDecoder(bytes.NewReader(src))
		dec.KnownFields(true)

		if decErr := dec.Decode(&s); decErr != nil && !errors.Is(decErr, io.EOF) {
			return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, decErr)
		}
	}

	if s.Proxy.Provider == "" {
		s.Proxy.Provider = DefaultProxy
	}

	if s.Proxy.HTTPPort == 0 {
		s.Proxy.HTTPPort = DefaultHTTPPort
	}

	if s.UI.Port == 0 {
		s.UI.Port = DefaultUIPort
	}

	if s.Logs.Keep <= 0 {
		s.Logs.Keep = DefaultLogRuns
	}

	if s.Proxy.HTTPSPort == 0 {
		s.Proxy.HTTPSPort = DefaultHTTPSPort
	}

	if len(s.Templates) == 0 {
		s.Templates = []string{filepath.Join(dir, "templates")}
	}

	for i, t := range s.Templates {
		if rest, ok := strings.CutPrefix(t, "~/"); ok {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				return Settings{}, fmt.Errorf("find the home directory: %w", homeErr)
			}

			s.Templates[i] = filepath.Join(home, rest)
		}
	}

	return s, nil
}
