// Package template reads a template's localspace.yaml and checks it statically: fields, values and references, each
// problem reported at the line it is about.
package template

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
)

// FileName is the template file inside a template's directory.
const FileName = "localspace.yaml"

// Template is a template's localspace.yaml.
type Template struct {
	Defaults  Defaults            `yaml:"defaults"`
	Repos     map[string]string   `yaml:"repos"`
	Services  map[string]Service  `yaml:"services"`
	Resources map[string]Resource `yaml:"resources"`
}

// Defaults apply to every service unless a workspace chooses otherwise.
type Defaults struct {
	Ref string `yaml:"ref"`
}

// Service is one process or container of the system.
type Service struct {
	Repo      string            `yaml:"repo"`
	Dir       string            `yaml:"dir"`
	Run       string            `yaml:"run"`
	Command   string            `yaml:"command"`
	Setup     string            `yaml:"setup"`
	Port      int               `yaml:"port"`
	Expose    bool              `yaml:"expose"`
	Env       map[string]string `yaml:"env"`
	Ready     string            `yaml:"ready"`
	OnSwitch  string            `yaml:"on_switch"`
	RebuildOn []string          `yaml:"rebuild_on"`
	Shared    bool              `yaml:"shared"`
}

// Resource is a stateful dependency created per workspace.
type Resource struct {
	Kind         string `yaml:"kind"`
	Version      int    `yaml:"version"`
	Seed         string `yaml:"seed"`
	ReadonlyRole bool   `yaml:"readonly_role"`
}

const (
	runContainer = "container"
	runProcess   = "process"
	maxPort      = 65535
	attrName     = "name"
)

var (
	// Service and resource keys become container aliases and host names, so they must be DNS labels.
	keyPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// Decoder messages: "line 11: field exspose not found in type template.Service" and "yaml: line 5: ...".
	unknownField = regexp.MustCompile(`^line (\d+): field (\S+) not found in type \S+$`)
	lineMessage  = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)
)

// Validate reads dir/localspace.yaml and returns every problem in it. The error is for a template that cannot be
// found or read; problems in a template that can be read are in the report.
func Validate(dir string) (contract.TemplateReport, error) {
	file := filepath.Join(dir, FileName)
	report := contract.TemplateReport{Template: filepath.Base(dir), File: file, Problems: []contract.Problem{}}

	src, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return report, contract.Errorf(contract.NotFound, "no %s in %s", FileName, dir)
	}

	if err != nil {
		return report, fmt.Errorf("read template: %w", err)
	}

	c := &checker{dir: dir, report: &report}
	c.parse(src)

	slices.SortStableFunc(report.Problems, func(a, b contract.Problem) int { return a.Line - b.Line })

	return report, nil
}

type checker struct {
	dir    string
	root   *yaml.Node
	t      Template
	report *contract.TemplateReport
}

// parse decodes src strictly, recording unknown fields and wrong types as problems, then checks what it decoded.
func (c *checker) parse(src []byte) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		c.addDecodeError(err.Error())

		return
	}

	c.root = &root

	dec := yaml.NewDecoder(bytes.NewReader(src))
	dec.KnownFields(true)

	err := dec.Decode(&c.t)

	var typeErr *yaml.TypeError

	switch {
	case errors.Is(err, io.EOF):
		c.addf(nil, "the template is empty")

		return
	case errors.As(err, &typeErr):
		for _, msg := range typeErr.Errors {
			c.addDecodeError(msg)
		}
	case err != nil:
		c.addDecodeError(err.Error())

		return
	}

	c.checkServices()
	c.checkResources()
}

func (c *checker) addDecodeError(msg string) {
	if m := unknownField.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		c.report.Problems = append(c.report.Problems, contract.Problem{
			Line: line, Message: fmt.Sprintf("unknown field %q", m[2]),
		})

		return
	}

	if m := lineMessage.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		c.report.Problems = append(c.report.Problems, contract.Problem{Line: line, Message: m[2]})

		return
	}

	c.report.Problems = append(c.report.Problems, contract.Problem{Message: msg})
}

// addf records a problem at the value found at path, or at the closest enclosing node that exists.
func (c *checker) addf(path []string, format string, args ...any) {
	p := contract.Problem{Path: strings.Join(path, "."), Message: fmt.Sprintf(format, args...)}
	if n := c.node(path); n != nil {
		p.Line, p.Column = n.Line, n.Column
	}

	c.report.Problems = append(c.report.Problems, p)
}

// node returns the value at path, or the deepest node on the way to it.
func (c *checker) node(path []string) *yaml.Node {
	if c.root == nil || len(c.root.Content) == 0 {
		return nil
	}

	n := c.root.Content[0]

	for _, key := range path {
		next := valueOf(n, key)
		if next == nil {
			return n
		}

		n = next
	}

	return n
}

func valueOf(mapping *yaml.Node, key string) *yaml.Node {
	if mapping.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}

	return nil
}

func (c *checker) checkServices() {
	for _, name := range slices.Sorted(maps.Keys(c.t.Services)) {
		at := func(field ...string) []string { return append([]string{"services", name}, field...) }
		s := c.t.Services[name]

		c.checkKey(at(), name)

		if _, isResource := c.t.Resources[name]; isResource {
			c.addf(at(), "%q is both a service and a resource, so references to it are ambiguous", name)
		}

		c.checkSource(at, name, s)
		c.checkRun(at, s)

		for _, key := range slices.Sorted(maps.Keys(s.Env)) {
			c.checkValue(at("env", key), s.Env[key])
		}
	}
}

func (c *checker) checkSource(at func(...string) []string, name string, s Service) {
	switch {
	case s.Repo == "":
		c.addf(at(), "service %q needs a repo", name)
	case c.t.Repos[s.Repo] == "":
		c.addf(at("repo"), "unknown repo %q; repos are listed under repos", s.Repo)
	}

	if s.Dir != "" && !filepath.IsLocal(s.Dir) {
		c.addf(at("dir"), "dir %q must stay inside the repository", s.Dir)
	}
}

func (c *checker) checkRun(at func(...string) []string, s Service) {
	switch s.Run {
	case "", runContainer:
	case runProcess:
		if s.Command == "" {
			c.addf(at("run"), "run: process needs a command")
		}
	default:
		c.addf(at("run"), "unknown run %q; use container or process", s.Run)
	}

	if s.Port < 0 || s.Port > maxPort {
		c.addf(at("port"), "port %d is out of range", s.Port)
	}

	if s.Expose && s.Port == 0 {
		c.addf(at("expose"), "expose needs a port")
	}

	switch s.OnSwitch {
	case "", "restart", "rebuild", "none":
	default:
		c.addf(at("on_switch"), "unknown on_switch %q; use restart, rebuild or none", s.OnSwitch)
	}
}

func (c *checker) checkResources() {
	for _, name := range slices.Sorted(maps.Keys(c.t.Resources)) {
		at := func(field ...string) []string { return append([]string{"resources", name}, field...) }
		r := c.t.Resources[name]

		c.checkKey(at(), name)

		if _, known := resourceAttributes(r.Kind); !known {
			if r.Kind == "" {
				c.addf(at(), "resource %q needs a kind", name)
			} else {
				c.addf(at("kind"), "unknown resource kind %q; built in: postgres, redis, volume", r.Kind)
			}
		}

		if r.ReadonlyRole && r.Kind != "postgres" {
			c.addf(at("readonly_role"), "readonly_role is only for postgres")
		}

		if r.Seed != "" {
			if _, err := os.Stat(c.resolve(r.Seed)); err != nil {
				c.addf(at("seed"), "seed %s does not exist", r.Seed)
			}
		}
	}
}

func (c *checker) checkKey(path []string, name string) {
	if !keyPattern.MatchString(name) {
		c.addf(path, "%q must be lowercase letters, digits and dashes, as it becomes a host name", name)
	}
}

// resolve turns a template path into a file path: relative to the template's directory, or under ~/.
func (c *checker) resolve(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}

	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(c.dir, path)
}

// checkValue checks every ${...} reference in an env value. A "$" not followed by "{" is literal.
func (c *checker) checkValue(path []string, value string) {
	rest := value

	for {
		start := strings.Index(rest, "${")
		if start < 0 {
			return
		}

		end := strings.IndexByte(rest[start:], '}')
		if end < 0 {
			c.addf(path, "%q has a ${ without its closing }", value)

			return
		}

		if msg := c.checkReference(rest[start+2 : start+end]); msg != "" {
			c.addf(path, "%s", msg)
		}

		rest = rest[start+end+1:]
	}
}

// checkReference returns what is wrong with the reference ref, the text between ${ and }, or "".
func (c *checker) checkReference(ref string) string {
	if path, ok := strings.CutPrefix(ref, "secret:"); ok {
		if path == "" {
			return "${secret:} needs a path"
		}

		return ""
	}

	if name, ok := strings.CutPrefix(ref, "env:"); ok {
		if name == "" {
			return "${env:} needs a variable name"
		}

		return ""
	}

	name, attr, found := strings.Cut(ref, ".")
	if !found {
		return fmt.Sprintf("${%s} needs the form name.attribute", ref)
	}

	if name == "workspace" {
		if !slices.Contains([]string{attrName, "slug"}, attr) {
			return fmt.Sprintf("${%s}: workspace has name and slug", ref)
		}

		return ""
	}

	if s, isService := c.t.Services[name]; isService {
		return checkServiceReference(name, attr, s)
	}

	if r, isResource := c.t.Resources[name]; isResource {
		return checkResourceReference(name, attr, r)
	}

	return fmt.Sprintf("unknown service or resource %q", name)
}

func checkServiceReference(name, attr string, s Service) string {
	switch attr {
	case "internal_url", "internal_host", "port":
		if s.Port == 0 {
			return fmt.Sprintf("%s needs service %q to have a port", attr, name)
		}
	case "public_url", "public_port":
		if !s.Expose {
			return fmt.Sprintf("%s needs service %q to have expose: true", attr, name)
		}
	default:
		return fmt.Sprintf("service %q has no %s; use internal_url, internal_host, port, public_url or public_port",
			name, attr)
	}

	return ""
}

func checkResourceReference(name, attr string, r Resource) string {
	attrs, known := resourceAttributes(r.Kind)
	if !known {
		return "" // the unknown kind is reported on the resource itself
	}

	if !slices.Contains(attrs, attr) {
		return fmt.Sprintf("%s resource %q has no %s; use %s", r.Kind, name, attr, strings.Join(attrs, ", "))
	}

	if attr == "readonly_url" && !r.ReadonlyRole {
		return fmt.Sprintf("readonly_url needs resource %q to have readonly_role: true", name)
	}

	return ""
}

// resourceAttributes lists what references can read from a built-in resource kind.
func resourceAttributes(kind string) ([]string, bool) {
	switch kind {
	case "postgres":
		return []string{"url", "readonly_url", "host", "port", attrName}, true
	case "redis":
		return []string{"url"}, true
	case "volume":
		return []string{attrName}, true
	default:
		return nil, false
	}
}
