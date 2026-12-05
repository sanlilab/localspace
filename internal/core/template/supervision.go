package template

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Restart policies.
const (
	// PolicyNo never starts a unit again by itself.
	PolicyNo = "no"
	// PolicyOnFailure starts a unit again that its engine reports exited or missing while the workspace expects it to
	// run. A unit the user stopped never restarts on its own.
	PolicyOnFailure = "on-failure"
)

// Defaults of restart and health, and the longest wait between two restarts.
const (
	DefaultRestartDelay  = time.Second
	MaxRestartDelay      = time.Minute
	DefaultRestartMax    = 5
	DefaultRestartWindow = 10 * time.Minute
	DefaultHealthEvery   = 30 * time.Second
	DefaultHealthTimeout = 5 * time.Second
	DefaultHealthRetries = 3
)

// Restart says when lo starts a service again by itself, as written: every field that is empty or nil takes its
// default.
//
//	restart: on-failure
//	restart: {policy: on-failure, delay: 1s, max: 5, window: 10m}
type Restart struct {
	Policy string `yaml:"policy"`
	// Delay is the wait before the first restart; each further restart in the window doubles it, up to a minute.
	Delay string `yaml:"delay"`
	// Max is how many restarts in Window the service gets before it is failed.
	Max    *int   `yaml:"max"`
	Window string `yaml:"window"`
}

// UnmarshalYAML reads restart written as a policy or as a mapping.
func (r *Restart) UnmarshalYAML(n *yaml.Node) error {
	type plain Restart

	return decodeShort(n, "restart", &r.Policy, (*plain)(r), "policy", "delay", "max", "window")
}

// Health says how lo checks a running service, as written.
//
//	health: /health
//	health: {check: /health, every: 30s, timeout: 5s, retries: 3, restart: true}
type Health struct {
	// Check is as ready: empty for the service's ready check, /path for an HTTP GET on its port, else a shell
	// command that exits 0.
	Check   string `yaml:"check"`
	Every   string `yaml:"every"`
	Timeout string `yaml:"timeout"`
	// Retries is how many checks in a row must fail before the service is unhealthy.
	Retries *int `yaml:"retries"`
	// Restart restarts a service that is unhealthy, within the limits of its restart rules.
	Restart bool `yaml:"restart"`
}

// UnmarshalYAML reads health written as a check or as a mapping.
func (h *Health) UnmarshalYAML(n *yaml.Node) error {
	type plain Health

	return decodeShort(n, "health", &h.Check, (*plain)(h), "check", "every", "timeout", "retries", "restart")
}

// decodeShort reads n written as a scalar, which sets *scalar, or as a mapping of keys, which decodes into plain.
// The template decoder's strictness does not reach a custom type, so the keys are checked here.
func decodeShort(n *yaml.Node, what string, scalar *string, plain any, keys ...string) error {
	if n.Kind == yaml.ScalarNode {
		*scalar = n.Value

		return nil
	}

	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: %s is a %s, or a mapping of %s", n.Line, what, keys[0], strings.Join(keys, ", "))
	}

	for i := 0; i < len(n.Content); i += 2 {
		if key := n.Content[i]; !slices.Contains(keys, key.Value) {
			return fmt.Errorf("line %d: unknown field %q in %s; it takes %s", key.Line, key.Value, what,
				strings.Join(keys, ", "))
		}
	}

	return n.Decode(plain)
}

// RestartRules are the rules of restart with every default filled in.
type RestartRules struct {
	// OnFailure is set for the policy on-failure; without it only an unhealthy service with health.restart restarts.
	OnFailure bool
	Delay     time.Duration
	Max       int
	Window    time.Duration
}

// Backoff is the wait before restart number n in the window, counted from 0: Delay, doubled for each restart before
// it, up to [MaxRestartDelay].
func (r RestartRules) Backoff(n int) time.Duration {
	d := r.Delay
	for range n {
		if d >= MaxRestartDelay {
			break
		}

		d *= 2
	}

	return min(d, MaxRestartDelay)
}

// RestartRules are the restart rules of s: its restart, or the defaults when it has none, which still limit the
// restarts of an unhealthy service.
func (s Service) RestartRules() RestartRules {
	r := s.Restart
	if r == nil {
		r = &Restart{}
	}

	return RestartRules{
		OnFailure: r.Policy == PolicyOnFailure,
		Delay:     duration(r.Delay, DefaultRestartDelay),
		Max:       count(r.Max, DefaultRestartMax),
		Window:    duration(r.Window, DefaultRestartWindow),
	}
}

// HealthRules are the rules of health with every default filled in.
type HealthRules struct {
	Check   string
	Every   time.Duration
	Timeout time.Duration
	Retries int
	Restart bool
}

// HealthRules are the health rules of s; false when it has none.
func (s Service) HealthRules() (HealthRules, bool) {
	h := s.Health
	if h == nil {
		return HealthRules{}, false
	}

	check := h.Check
	if check == "" {
		check = s.Ready
	}

	return HealthRules{
		Check:   check,
		Every:   duration(h.Every, DefaultHealthEvery),
		Timeout: duration(h.Timeout, DefaultHealthTimeout),
		Retries: count(h.Retries, DefaultHealthRetries),
		Restart: h.Restart,
	}, true
}

// duration is the value of text, a duration that validation accepted, or def when text is empty.
func duration(text string, def time.Duration) time.Duration {
	if text == "" {
		return def
	}

	d, err := time.ParseDuration(text)
	if err != nil {
		return def
	}

	return d
}

func count(n *int, def int) int {
	if n == nil {
		return def
	}

	return *n
}

// checkSupervision checks the restart and health of s: values that make sense, on a service that keeps running.
func (c *checker) checkSupervision(at func(...string) []string, s Service) {
	if s.Restart == nil && s.Health == nil {
		return
	}

	if s.Oneshot {
		for _, f := range []struct {
			name string
			set  bool
		}{{"restart", s.Restart != nil}, {"health", s.Health != nil}} {
			if f.set {
				c.addf(at(f.name), "a oneshot runs to completion; %s is for a service that keeps running", f.name)
			}
		}
	}

	if r := s.Restart; r != nil {
		switch r.Policy {
		case "", PolicyNo, PolicyOnFailure:
		default:
			c.addf(
				at("restart", "policy"),
				"unknown restart policy %q; use %s or %s",
				r.Policy,
				PolicyNo,
				PolicyOnFailure,
			)
		}

		c.checkDuration(at("restart", "delay"), "delay", r.Delay)
		c.checkDuration(at("restart", "window"), "window", r.Window)
		c.checkAtLeastOne(at("restart", "max"), "max", r.Max)
	}

	if h := s.Health; h != nil {
		c.checkDuration(at("health", "every"), "every", h.Every)
		c.checkDuration(at("health", "timeout"), "timeout", h.Timeout)
		c.checkAtLeastOne(at("health", "retries"), "retries", h.Retries)
		c.checkHealthCheck(at("health"), s, h)
	}
}

// checkHealthCheck refuses a health that has nothing to run: with no command, it needs the port its check asks.
func (c *checker) checkHealthCheck(path []string, s Service, h *Health) {
	check := h.Check
	if check == "" {
		check = s.Ready
	}

	runsCommand := check != "" && !strings.HasPrefix(check, "/")
	if !runsCommand && s.Port == 0 && !s.Oneshot {
		c.addf(path, "health needs a port to check, or a check that is a command")
	}
}

func (c *checker) checkDuration(path []string, field, text string) {
	if text == "" {
		return
	}

	d, err := time.ParseDuration(text)

	switch {
	case err != nil:
		c.addf(path, "%s %q is not a duration, such as 500ms, 30s or 10m", field, text)
	case d <= 0:
		c.addf(path, "%s must be more than zero", field)
	}
}

func (c *checker) checkAtLeastOne(path []string, field string, n *int) {
	if n != nil && *n < 1 {
		c.addf(path, "%s must be 1 or more", field)
	}
}
