// Package config reads the machine settings: what runs a template on this machine.
package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
)

// Settings are ~/.localspace/config.yaml.
type Settings struct {
	Engines Engines        `yaml:"engines"`
	Proxy   ProxySettings  `yaml:"proxy"`
	DNS     DNSSettings    `yaml:"dns"`
	UI      UISettings     `yaml:"ui"`
	MCP     MCPSettings    `yaml:"mcp"`
	Logs    LogSettings    `yaml:"logs"`
	Usage   UsageSettings  `yaml:"usage"`
	Updates UpdateSettings `yaml:"updates"`
	Dirs    DirSettings    `yaml:"dirs"`
	Notify  NotifySettings `yaml:"notify"`
	// ContextPattern is a regular expression: in worktree mode the first match in the branch name is the
	// development context of the workspace. Empty gives no context.
	ContextPattern string                      `yaml:"context_pattern"`
	Secrets        string                      `yaml:"secrets"`
	Ports          string                      `yaml:"ports"`
	Templates      []string                    `yaml:"templates"`
	Resources      map[string]ResourceDefaults `yaml:"resources"`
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

// DirSettings choose where localspace clones the repos that templates give by URL, and where it makes the worktrees
// of workspaces; Templates replace them for one template. An empty directory falls back to the next: the template's,
// the machine's, then the localspace home's repos/ and worktrees/.
type DirSettings struct {
	Repos     string                  `yaml:"repos,omitempty"`
	Worktrees string                  `yaml:"worktrees,omitempty"`
	Templates map[string]TemplateDirs `yaml:"templates,omitempty"`
}

// TemplateDirs are the directories of one template's clones and worktrees.
type TemplateDirs struct {
	Repos     string `yaml:"repos,omitempty"`
	Worktrees string `yaml:"worktrees,omitempty"`
}

// ReposOf is the directory the clones of template go in; empty when the settings name none.
func (d DirSettings) ReposOf(template string) string {
	return cmp.Or(d.Templates[template].Repos, d.Repos)
}

// WorktreesOf is the directory the worktrees of template's workspaces go in; empty when the settings name none.
func (d DirSettings) WorktreesOf(template string) string {
	return cmp.Or(d.Templates[template].Worktrees, d.Worktrees)
}

// Expanded is d with ~/ in each directory turned into the home directory; it refuses a directory that is not
// absolute, and leaves d as it is.
func (d DirSettings) Expanded() (DirSettings, error) {
	if err := expandEach(&d.Repos, &d.Worktrees); err != nil {
		return d, fmt.Errorf("dirs: %w", err)
	}

	templates := make(map[string]TemplateDirs, len(d.Templates))

	for name, t := range d.Templates {
		if err := expandEach(&t.Repos, &t.Worktrees); err != nil {
			return d, fmt.Errorf("dirs.templates.%s: %w", name, err)
		}

		templates[name] = t
	}

	d.Templates = templates

	return d, nil
}

func expandEach(dirs ...*string) error {
	for _, dir := range dirs {
		*dir = ExpandHome(*dir)
		if *dir != "" && !filepath.IsAbs(*dir) {
			return fmt.Errorf("%q is not an absolute path or a path that starts with ~/", *dir)
		}
	}

	return nil
}

// Defaults of settings that are not the proxy's (see proxy.go for those).
const (
	DefaultUIPort = 7090
	// DefaultLogRuns is how many earlier runs of each unit keep their log.
	DefaultLogRuns = 20
)

// UISettings choose where `lo ui serve` listens on 127.0.0.1, and the host names a reverse proxy in front of it may
// carry, such as devbox.tailnet.ts.net.
type UISettings struct {
	Port  int      `yaml:"port"`
	Hosts []string `yaml:"hosts"`
}

// uiHost is a host name with an optional port, as a Host header carries it.
var uiHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)

// Validate refuses a host that a Host header cannot carry.
func (u UISettings) Validate() error {
	for _, h := range u.Hosts {
		if !uiHost.MatchString(h) {
			return contract.Errorf(contract.Invalid,
				"ui.hosts: %q must be a lowercase host name, with a port or without, such as devbox.example.ts.net", h)
		}
	}

	return nil
}

// MCPSettings choose whether `lo mcp` serves coding agents. It is off until turned on: it lets an agent start,
// stop and run commands in workspaces.
type MCPSettings struct {
	Enabled bool `yaml:"enabled"`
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

// UsageSettings choose whether what workspaces use is recorded, for each template's averages and the question
// before a start the machine looks short for.
type UsageSettings struct {
	// Record is on unless set to false.
	Record *bool `yaml:"record"`
}

// Records reports whether usage is recorded.
func (u UsageSettings) Records() bool {
	return u.Record == nil || *u.Record
}

// NotifySettings choose whether the supervisor shows a desktop notification when a service gives up, turns unhealthy,
// goes over its memory limit, or is healthy again.
type NotifySettings struct {
	// Enabled is on unless set to false.
	Enabled *bool `yaml:"enabled"`
}

// On reports whether notifications are on.
func (n NotifySettings) On() bool {
	return n.Enabled == nil || *n.Enabled
}

// ValidateContextPattern refuses a context_pattern that is not a regular expression.
func ValidateContextPattern(pattern string) error {
	if _, err := regexp.Compile(pattern); err != nil {
		return fmt.Errorf("context_pattern %q is not a regular expression: %w", pattern, err)
	}

	return nil
}

// noUpdateCheck is the environment variable that turns the look for a newer release off.
const noUpdateCheck = "LOCALSPACE_NO_UPDATE_CHECK"

// UpdateSettings choose whether a command and the dashboard look for a newer release of localspace, at most once a
// day, and say so when they find one.
type UpdateSettings struct {
	// Check is on unless set to false.
	Check *bool `yaml:"check"`
}

// Checks reports whether commands and the dashboard look for a newer release: the setting, unless the environment
// turns it off.
func (u UpdateSettings) Checks() bool {
	return os.Getenv(noUpdateCheck) == "" && (u.Check == nil || *u.Check)
}

// UsageRecordEvery is how often a long-running command, such as lo ui serve or lo mcp, records what the running
// workspaces use.
const UsageRecordEvery = 5 * time.Minute

const homeMode = 0o700

// fileName is the settings file in [Dir]; templatesDir the directory of templates beside it.
const (
	fileName     = "config.yaml"
	templatesDir = "templates"
)

// Dir is the configuration directory, which holds config.yaml and the templates: $XDG_CONFIG_HOME/localspace when
// XDG_CONFIG_HOME is set, else [Home].
func Dir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "localspace"), nil
	}

	return Home()
}

// legacyDir is where the configuration lived before it moved into [Home]: ~/.config/localspace.
func legacyDir() (string, error) {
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

// makeHome creates the localspace home at home, readable by the user only, unless it is there.
func makeHome(home string) error {
	if err := os.MkdirAll(home, homeMode); err != nil {
		return fmt.Errorf("create %s: %w", home, err)
	}

	return nil
}

// LoadFile reads the settings file at file. A missing file means the defaults; template directories default to
// templates beside it, and a leading ~/ in them is the home directory.
func LoadFile(file string) (Settings, error) {
	text, err := read(file)
	if err != nil {
		return Settings{}, err
	}

	return parse(file, text)
}

// read is the content of the settings file at file; none when there is no file.
func read(file string) ([]byte, error) {
	text, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	return text, nil
}

// parse is the settings that text gives, the content of the settings file at file; see [LoadFile]. No text sets
// nothing, which means the defaults.
func parse(file string, text []byte) (Settings, error) {
	dir := filepath.Dir(file)

	// Decoding keeps what the file does not set, so the defaults that are not zero values go in first.
	s := Settings{Proxy: ProxySettings{HTTPS: DefaultHTTPS}}

	dec := yaml.NewDecoder(bytes.NewReader(text))
	dec.KnownFields(true)

	err := dec.Decode(&s)
	if err != nil && !errors.Is(err, io.EOF) {
		return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, err)
	}

	if s.UI.Port == 0 {
		s.UI.Port = DefaultUIPort
	}

	if s.Logs.Keep <= 0 {
		s.Logs.Keep = DefaultLogRuns
	}

	s.Proxy = s.Proxy.WithDefaults()

	if err = s.Proxy.Validate(); err != nil {
		return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, err)
	}

	if err = s.DNS.Validate(s.Proxy); err != nil {
		return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, err)
	}

	if err = ValidateContextPattern(s.ContextPattern); err != nil {
		return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, err)
	}

	if err = s.UI.Validate(); err != nil {
		return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, err)
	}

	if s.Dirs, err = s.Dirs.Expanded(); err != nil {
		return Settings{}, contract.Errorf(contract.Invalid, "%s: %w", file, err)
	}

	if len(s.Templates) == 0 {
		s.Templates = []string{filepath.Join(dir, templatesDir)}
	}

	for i, t := range s.Templates {
		s.Templates[i] = ExpandHome(t)
	}

	return s, nil
}

// ExpandHome turns a leading ~/ into the user's home directory; path is returned as it is when it has none or the
// home directory is unknown.
func ExpandHome(path string) string {
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}

	return filepath.Join(home, rest)
}
