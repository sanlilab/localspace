// Package remote reads the URL of a service or resource that runs elsewhere: the attributes the URL gives to
// references, how it shows with its secrets hidden, and how a pick names it.
package remote

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/ref"
)

// Attribute names a URL gives.
const (
	URL          = "url"
	InternalURL  = "internal_url"
	PublicURL    = "public_url"
	Host         = "host"
	InternalHost = "internal_host"
	Port         = "port"
	PublicPort   = "public_port"
	Name         = "name"
	// WebSocketURL and InternalWebSocketURL are public_url and internal_url with a WebSocket scheme.
	WebSocketURL         = "websocket_url"
	InternalWebSocketURL = "internal_websocket_url"
)

// Prefix starts a pick that names a remote of the template: remote:staging.
const Prefix = "remote:"

// WorkspacePrefix starts a pick that names the workspace whose service an external part reaches: workspace:backend.
const WorkspacePrefix = "workspace:"

// Auto is the pick that gives an external part back to the order of its sources.
const Auto = "auto"

var scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// ServiceAttrs are the built-in attributes of a service that its remote's URL gives.
func ServiceAttrs() []string {
	return []string{
		URL, InternalURL, PublicURL, Host, InternalHost, Port, PublicPort, WebSocketURL, InternalWebSocketURL,
	}
}

// Gives reports whether a URL can give the attribute attr to a reference, whatever the URL is: a service's built-in
// attributes, and the name of a database in the path of a resource's.
func Gives(attr string, resource bool) bool {
	if attr == Name {
		return resource
	}

	return slices.Contains(ServiceAttrs(), attr)
}

// IsURL reports whether s is a URL with a scheme, such as https://host or postgres://host/db.
func IsURL(s string) bool {
	return scheme.MatchString(s)
}

// Kind is how a pick names where a service or resource runs.
type Kind int

// Kinds of pick.
const (
	// Ref is a branch, a checkout path, or, for a resource, local.
	Ref Kind = iota
	// Template is remote:<name>, a remote the template lists.
	Template
	// Entered is a URL, or ${secret:...} holding one, given when the workspace is made or switched.
	Entered
	// Workspace is workspace:<name>, a workspace whose service an external part reaches.
	Workspace
)

// KindOf says how pick names its target, and the name of the remote or workspace for [Template] and [Workspace].
func KindOf(pick string) (Kind, string) {
	if name, ok := strings.CutPrefix(pick, Prefix); ok {
		return Template, name
	}

	if name, ok := strings.CutPrefix(pick, WorkspacePrefix); ok {
		return Workspace, name
	}

	if IsURL(pick) || IsSecret(pick) {
		return Entered, ""
	}

	return Ref, ""
}

// IsSecret reports whether s is exactly one ${secret:path} reference.
func IsSecret(s string) bool {
	refs, err := ref.Scan(s)

	return err == nil && len(refs) == 1 && refs[0].Kind == ref.Secret && refs[0].Raw == s && refs[0].Path != ""
}

// Derive is what the URL raw gives: the attributes a reference reads from a remote without the template listing
// them. The URL itself is always there; the others only when raw holds them.
func Derive(raw string) map[string]string {
	out := map[string]string{URL: raw, InternalURL: raw, PublicURL: raw}

	if ws, ok := WebSocket(raw); ok {
		out[WebSocketURL], out[InternalWebSocketURL] = ws, ws
	}

	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return out
	}

	out[Host], out[InternalHost] = u.Hostname(), u.Hostname()

	if p := portOf(u); p != "" {
		out[Port], out[PublicPort] = p, p
	}

	if name := strings.Trim(u.Path, "/"); name != "" {
		out[Name] = name
	}

	return out
}

// portOf is the port in u, else the one its scheme stands for; "" when it names neither.
func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}

	switch strings.ToLower(u.Scheme) {
	case "http", "ws":
		return "80"
	case "https", "wss":
		return "443"
	case "postgres", "postgresql":
		return "5432"
	case "mongodb":
		return "27017"
	case "redis", "rediss":
		return "6379"
	case "mysql":
		return "3306"
	case "amqp":
		return "5672"
	case "amqps":
		return "5671"
	}

	return ""
}

// Hide is raw as output may show it: a ${secret:...} reference and the password of a user in the URL are
// replaced by [contract.Masked], and ${env:...} references are left for the caller to have expanded.
func Hide(raw string) string {
	hidden, err := ref.Expand(raw, func(r ref.Ref) (string, error) {
		if r.Kind == ref.Secret {
			return contract.Masked, nil
		}

		return r.Raw, nil
	})
	if err != nil {
		return raw
	}

	_, rest, found := strings.Cut(hidden, "://")
	if !found {
		return hidden
	}

	authority, tail := rest, ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority, tail = rest[:i], rest[i:]
	}

	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return hidden
	}

	user, _, hasPassword := strings.Cut(authority[:at], ":")
	if !hasPassword {
		return hidden
	}

	return hidden[:len(hidden)-len(rest)] + user + ":" + contract.Masked + authority[at:] + tail
}

// WebSocket is the http or https URL raw with the WebSocket scheme of the same security, ws or wss; ok is false for
// a URL of another scheme.
func WebSocket(raw string) (string, bool) {
	if rest, ok := strings.CutPrefix(raw, "https://"); ok {
		return "wss://" + rest, true
	}

	if rest, ok := strings.CutPrefix(raw, "http://"); ok {
		return "ws://" + rest, true
	}

	return "", false
}
