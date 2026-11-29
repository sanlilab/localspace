package draft

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
)

// envFiles are the dotenv files a service's env is read from, the committed example first: it says what the
// service expects, where .env may hold one developer's values.
func envFiles() []string { return []string{".env.example", ".env"} }

// readServices completes each service: how it runs, the variables its dotenv files set, its port and whether the
// browser opens it.
func (d *drafter) readServices() {
	for _, s := range d.sortedServices() {
		d.begin("reading " + s.name)

		if s.fromSource() {
			d.readSource(s)
		}

		d.describe(s)
	}
}

func (d *drafter) readSource(s *service) {
	r := d.repoNamed(s.repo)
	dir := path.Join(r.dir, s.dir)
	files := sub(d.fsys, dir)

	if s.found == (discover.Result{}) {
		s.found = discover.Detect(files)
	}

	s.vars = append(s.vars, dotenv(files, path.Join(r.name, s.dir))...)

	if s.port.v == 0 {
		s.port.v, s.portFrom = portVar(s.vars)
	}

	if port, ok := frameworkPorts()[s.found.Framework]; ok && s.port.v == 0 {
		s.port = guessed[int]{v: port, why: fmt.Sprintf("no port found, %s's default", s.found.Framework)}
	}

	if s.port.v == 0 {
		s.notes = append(s.notes, "no port found; add port: if "+s.name+" listens on one")
	}

	if s.found.Command == "" && !s.found.Dockerfile {
		s.notes = append(s.notes, "no start command or Dockerfile found; add command:")
	}

	if slices.Contains(browserFrameworks(), s.found.Framework) {
		s.expose = guessed[bool]{v: true, why: s.found.Framework + " serves pages the browser opens"}
	}
}

// describe finishes s's step: what runs and on which port.
func (d *drafter) describe(s *service) {
	what := []string{s.image}
	if s.fromSource() {
		what = []string{s.found.Framework, s.found.Command}
		if s.found.Command == "" && s.found.Dockerfile {
			what[1] = "Dockerfile"
		}
	}

	status := contract.DraftCertain

	switch {
	case s.port.why != "":
		status = contract.DraftGuess

		what = append(what, fmt.Sprintf("no port found → %d assumed", s.port.v))
	case s.port.v > 0:
		what = append(what, fmt.Sprintf("port %d (%s)", s.port.v, s.portFrom))
	}

	if len(s.notes) > 0 {
		status = contract.DraftGuess

		what = append(what, s.notes...)
	}

	what = slices.DeleteFunc(what, func(w string) bool { return w == "" })
	d.finish(status, s.name+"  "+strings.Join(what, " · "))
}

// dotenv is the variables the dotenv files in fsys set, the first file's value winning; at names the directory.
func dotenv(fsys fs.FS, at string) []foundVar {
	seen := map[string]bool{}

	var vars []foundVar

	for _, name := range envFiles() {
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			continue
		}

		m, err := godotenv.UnmarshalBytes(src)
		if err != nil {
			continue
		}

		for _, k := range sortedKeys(m) {
			if !seen[k] {
				seen[k] = true

				vars = append(vars, foundVar{key: k, value: m[k], from: path.Join(at, name)})
			}
		}
	}

	return vars
}

// portVar is the port a PORT variable sets, and where.
func portVar(vars []foundVar) (int, string) {
	for _, v := range vars {
		if v.key != portKey {
			continue
		}

		if port, err := strconv.Atoi(v.value); err == nil && port > 0 {
			return port, v.from + " PORT"
		}
	}

	return 0, ""
}

const portKey = "PORT"

// frameworkPorts are the ports frameworks listen on when nothing says otherwise.
//
//nolint:mnd // the frameworks' documented defaults
func frameworkPorts() map[string]int {
	return map[string]int{
		discover.Vite: 5173, discover.SvelteKit: 5173, discover.Astro: 4321, discover.Next: 3000, discover.Nuxt: 3000,
		discover.NestJS: 3000, discover.Express: 3000, discover.Fastify: 3000, discover.Strapi: 1337,
		discover.Rails: 3000, discover.Django: 8000, discover.FastAPI: 8000, discover.Laravel: 8000,
		discover.Flask: 5000, discover.Go: 8080,
	}
}

// browserFrameworks serve pages, so the browser opens them and they need a public URL.
func browserFrameworks() []string {
	return []string{discover.Vite, discover.SvelteKit, discover.Astro, discover.Next, discover.Nuxt}
}
