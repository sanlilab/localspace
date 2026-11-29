package draft

import (
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
)

// composeFile is the part of a compose file a draft reads.
type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image       string        `yaml:"image"`
	Build       composeBuild  `yaml:"build"`
	Ports       []composePort `yaml:"ports"`
	Environment composeEnv    `yaml:"environment"`
}

// composeBuild is build: as a context path, or a mapping with one.
type composeBuild struct{ context string }

func (b *composeBuild) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		b.context = n.Value

		return nil
	}

	var long struct {
		Context string `yaml:"context"`
	}

	if err := n.Decode(&long); err != nil {
		return fmt.Errorf("decode build: %w", err)
	}

	b.context = long.Context
	if b.context == "" {
		b.context = "."
	}

	return nil
}

// composePort is one entry of ports: "8080:3000", "127.0.0.1:8080:3000/tcp", 3000, or {target, published}.
type composePort struct{ target, published int }

func (p *composePort) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		spec, _, _ := strings.Cut(n.Value, "/")
		parts := strings.Split(spec, ":")
		p.target, _ = strconv.Atoi(parts[len(parts)-1])

		if len(parts) > 1 {
			p.published, _ = strconv.Atoi(parts[len(parts)-2])
		}

		return nil
	}

	var long struct {
		Target    int    `yaml:"target"`
		Published string `yaml:"published"`
	}

	if err := n.Decode(&long); err != nil {
		return fmt.Errorf("decode port: %w", err)
	}

	p.target = long.Target
	p.published, _ = strconv.Atoi(long.Published)

	return nil
}

// composeEnv is environment: as a mapping or a list of KEY=value.
type composeEnv map[string]string

func (e *composeEnv) UnmarshalYAML(n *yaml.Node) error {
	*e = composeEnv{}

	if n.Kind == yaml.SequenceNode {
		var list []string
		if err := n.Decode(&list); err != nil {
			return fmt.Errorf("decode environment: %w", err)
		}

		for _, item := range list {
			if k, v, ok := strings.Cut(item, "="); ok {
				(*e)[k] = v
			}
		}

		return nil
	}

	var m map[string]string
	if err := n.Decode(&m); err != nil {
		return fmt.Errorf("decode environment: %w", err)
	}

	if m != nil {
		*e = m
	}

	return nil
}

// composeNames are the files compose reads, in the order it looks for them.
func composeNames() []string {
	return []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}
}

// readCompose reads the compose file of the root and of each repository: its databases and caches become
// resources, what it builds services of the repository holding the build context, other images image services.
func (d *drafter) readCompose() {
	dirs := []string{"."}

	for _, r := range d.repos {
		if r.dir != "." {
			dirs = append(dirs, r.dir)
		}
	}

	for _, dir := range dirs {
		for _, name := range composeNames() {
			file := path.Join(dir, name)
			if exists(d.fsys, file) {
				d.readComposeFile(file)

				break
			}
		}
	}
}

func (d *drafter) readComposeFile(file string) {
	d.begin("reading " + file)

	src, err := fs.ReadFile(d.fsys, file)

	var c composeFile
	if err == nil {
		err = yaml.Unmarshal(src, &c)
	}

	if err != nil {
		d.guessf("%s cannot be read (%v); left out", file, err)

		return
	}

	var found []string

	for _, name := range sortedKeys(c.Services) {
		if item := d.addComposeService(path.Dir(file), file, name, c.Services[name]); item != "" {
			found = append(found, item)
		}
	}

	if len(found) == 0 {
		d.guessf("%s: no service lo init can use", file)

		return
	}

	d.finish(contract.DraftCertain, file+": "+strings.Join(found, ", "))
}

// addComposeService adds what the compose service name of file, in dir, becomes and says what it is, or "" when it
// is left out.
func (d *drafter) addComposeService(dir, file, name string, cs composeService) string {
	target, published := ports(cs.Ports)

	if kind, version, tagged := resourceKind(cs.Image); kind != "" {
		r := &resource{name: d.unique(name), kind: kind, hosts: []string{name}, published: published}
		r.version.v = version

		if !tagged && kind != kindS3 {
			r.version.why = fmt.Sprintf("%s in %s has no version tag, so the provider's default", cs.Image, file)
		}

		d.resources = append(d.resources, r)

		return fmt.Sprintf("%s (%s)", cs.Image, r.name)
	}

	s := &service{hosts: []string{name}, published: published, vars: composeVars(file, cs.Environment)}
	if target > 0 {
		s.port.v, s.portFrom = target, file+" ports"
	}

	switch {
	case cs.Build.context != "":
		return d.addComposeBuild(dir, file, name, cs.Build.context, s)
	case cs.Image != "":
		s.name, s.image = d.unique(name), cs.Image
		d.services = append(d.services, s)

		return fmt.Sprintf("%s (%s)", cs.Image, s.name)
	}

	d.guessf("%s: %s has neither image nor build; left out", file, name)

	return ""
}

func (d *drafter) addComposeBuild(dir, file, name, context string, s *service) string {
	at := path.Join(dir, context)
	if !fs.ValidPath(at) {
		d.guessf("%s: %s builds %s, outside this directory; left out", file, name, context)

		return ""
	}

	r, inside, ok := d.repoOf(at)
	if !ok {
		d.guessf("%s: %s builds %s, which is in no git repository; left out", file, name, at)

		return ""
	}

	s.name, s.repo, s.dir = d.unique(name), r.name, inside
	d.services = append(d.services, s)
	d.covered[r.name] = true

	return fmt.Sprintf("build %s (%s)", path.Join(r.name, inside), s.name)
}

func composeVars(file string, env composeEnv) []foundVar {
	vars := make([]foundVar, 0, len(env))
	for _, k := range sortedKeys(env) {
		vars = append(vars, foundVar{key: k, value: env[k], from: file, compose: true})
	}

	return vars
}

// ports is the first port a compose service listens on and every port it publishes on the host.
func ports(list []composePort) (int, []int) {
	target := 0

	var published []int

	for _, p := range list {
		if target == 0 {
			target = p.target
		}

		if p.published > 0 {
			published = append(published, p.published)
		}
	}

	return target, published
}

// Resource kinds a compose image can be.
const (
	kindPostgres = "postgres"
	kindRedis    = "redis"
	kindMongo    = "mongo"
	kindS3       = "s3"
)

// resourceKind is the resource kind an image runs, its major version, and whether its tag names one; "" for an
// image that is not a resource. Package discover names the images it knows; MinIO is an S3 server.
func resourceKind(image string) (string, int, bool) {
	if image == "" {
		return "", 0, false
	}

	ref, _, _ := strings.Cut(image, "@")
	base, tag, _ := strings.Cut(path.Base(ref), ":")

	kind := discover.Image(image)

	switch {
	case kind == kindPostgres || kind == kindRedis || kind == kindMongo:
	case base == "minio":
		return kindS3, 0, true
	default:
		return "", 0, false
	}

	digits := tag
	if i := strings.IndexFunc(tag, func(r rune) bool { return r < '0' || r > '9' }); i >= 0 {
		digits = tag[:i]
	}

	version, err := strconv.Atoi(digits)
	if err != nil {
		return kind, 0, false
	}

	return kind, version, true
}
