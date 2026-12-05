package template

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// maxPort is the highest TCP port.
const maxPort = 65535

var (
	platformPattern = regexp.MustCompile(`^linux/(amd64|arm64)$`)
	volumePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
)

// capabilities are the Linux capabilities cap_add may give a container: those a dev tool commonly asks for, without
// the ones that hand it the host, such as SYS_ADMIN or SYS_MODULE.
func capabilities() []string {
	return []string{
		"IPC_LOCK", "NET_ADMIN", "NET_BIND_SERVICE", "NET_RAW", "SYS_NICE", "SYS_PTRACE", "SYS_RESOURCE", "SYS_TIME",
	}
}

// Container are the options of a service that runs as a container, as a docker-compose file writes them.
type Container struct {
	// Platform is the platform of the image, linux/amd64 or linux/arm64.
	Platform string `yaml:"platform"`
	// Entrypoint replaces the image's entrypoint; Args replace its CMD.
	Entrypoint Words    `yaml:"entrypoint"`
	Args       []string `yaml:"args"`
	// WorkingDir is the container's working directory, an absolute path.
	WorkingDir string `yaml:"working_dir"`
	// Publish are extra container ports, each published on a host port localspace allocates, which references read
	// as ${service.ports.<port>}.
	Publish []int `yaml:"publish"`
	// Volumes are bind mounts of host paths and named volumes of the user's, beside mounts of volume resources.
	Volumes []Volume `yaml:"volumes"`
	// CapAdd are Linux capabilities the container gets, from an allowed list.
	CapAdd []string `yaml:"cap_add"`
	// Oneshot is a job that runs to completion, such as a migration: it is done when it exits 0, and the services that
	// depend on it start after that.
	Oneshot bool `yaml:"oneshot"`
}

// Volume is a host path, Source, or a named volume of the user's, Volume, mounted at Target.
type Volume struct {
	Source   string `yaml:"source"`
	Volume   string `yaml:"volume"`
	Target   string `yaml:"target"`
	ReadOnly bool   `yaml:"read_only"`
}

// Words is a list of words that a template may also write as one word.
type Words []string

// UnmarshalYAML reads a scalar as a list of one word.
func (w *Words) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*w = Words{n.Value}

		return nil
	}

	var list []string
	if err := n.Decode(&list); err != nil {
		return err
	}

	*w = list

	return nil
}

// set are the container options c sets, by field name, in the order the template reference lists them.
func (c Container) set() []string {
	fields := []struct {
		name string
		set  bool
	}{
		{"platform", c.Platform != ""},
		{"entrypoint", len(c.Entrypoint) > 0},
		{"args", len(c.Args) > 0},
		{"working_dir", c.WorkingDir != ""},
		{"publish", len(c.Publish) > 0},
		{"volumes", len(c.Volumes) > 0},
		{"cap_add", len(c.CapAdd) > 0},
		{"oneshot", c.Oneshot},
	}

	var out []string

	for _, f := range fields {
		if f.set {
			out = append(out, f.name)
		}
	}

	return out
}

// checkContainer checks the container options of s: only a container takes them, and each holds a value the engine
// can use.
func (c *checker) checkContainer(at func(...string) []string, s Service) {
	if s.Image == "" && s.Run != runContainer {
		for _, field := range s.set() {
			c.addf(at(field), "%s needs a container: set run: container, or an image", field)
		}

		return
	}

	if s.Platform != "" && !platformPattern.MatchString(s.Platform) {
		c.addf(at("platform"), "platform %q is not linux/amd64 or linux/arm64", s.Platform)
	}

	if s.Command != "" {
		for _, field := range []string{"entrypoint", "args"} {
			if slices.Contains(s.set(), field) {
				c.addf(at(field), "command runs in a shell in place of the image's own; use command or %s", field)
			}
		}
	}

	if s.WorkingDir != "" && !path.IsAbs(s.WorkingDir) {
		c.addf(at("working_dir"), "working_dir %q must be an absolute path in the container", s.WorkingDir)
	}

	c.checkPublish(at, s)
	c.checkVolumes(at, s.Volumes)

	for _, capability := range s.CapAdd {
		if !slices.Contains(capabilities(), capability) {
			c.addf(at("cap_add"), "cap_add %q is not one of %s", capability, strings.Join(capabilities(), ", "))
		}
	}

	c.checkOneshot(at, s)
}

func (c *checker) checkPublish(at func(...string) []string, s Service) {
	seen := map[int]bool{}

	for _, p := range s.Publish {
		switch {
		case p < 1 || p > maxPort:
			c.addf(at("publish"), "publish %d is not a port", p)
		case p == s.Port:
			c.addf(at("publish"), "publish %d is the service's port, which is published already", p)
		case seen[p]:
			c.addf(at("publish"), "publish lists %d twice", p)
		}

		seen[p] = true
	}
}

func (c *checker) checkVolumes(at func(...string) []string, volumes []Volume) {
	for i, v := range volumes {
		vat := at("volumes", strconv.Itoa(i))

		switch {
		case (v.Source == "") == (v.Volume == ""):
			c.addf(vat, "a volume mounts a host path in source, or a named volume in volume")
		case v.Volume != "" && !volumePattern.MatchString(v.Volume):
			c.addf(append(vat, "volume"), "%q is not a volume name", v.Volume)
		}

		if !path.IsAbs(v.Target) {
			c.addf(append(vat, "target"), "target %q must be an absolute path in the container", v.Target)
		}
	}
}

func (c *checker) checkOneshot(at func(...string) []string, s Service) {
	if !s.Oneshot {
		return
	}

	fields := []struct {
		name string
		set  bool
	}{{"port", s.Port > 0}, {"expose", s.Expose}, {"ready", s.Ready != ""}}

	for _, f := range fields {
		if f.set {
			c.addf(at(f.name), "a oneshot runs to completion and answers nothing; it takes no %s", f.name)
		}
	}
}

// PortsAttr is the prefix of the attribute that reads the host port a published container port has.
const PortsAttr = "ports."

// publishedPort is the container port that attribute attr of s reads, such as 9090 for ports.9090; ok is false for
// another attribute, or a port s does not publish.
func (s Service) publishedPort(attr string) (int, bool) {
	raw, isPorts := strings.CutPrefix(attr, PortsAttr)
	if !isPorts {
		return 0, false
	}

	p, err := strconv.Atoi(raw)

	return p, err == nil && slices.Contains(s.Publish, p)
}

// publishProblem is what is wrong with reading attr, a ports.<port> attribute, from service name.
func publishProblem(name, attr string, s Service) string {
	if _, ok := s.publishedPort(attr); ok {
		return ""
	}

	return fmt.Sprintf("service %q does not publish %s; list it in publish", name,
		strings.TrimPrefix(attr, PortsAttr))
}
