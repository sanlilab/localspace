package core

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// The operating system sends a domain's queries to localspace's DNS server through a one-time resolver file, which
// only an administrator can write. `lo proxy dns setup`, run by someone at a terminal, writes it with sudo, which asks
// for their password there; nothing else in localspace runs sudo, the dashboard included.
const (
	macResolverDir    = "/etc/resolver"
	linuxResolvedDir  = "/etc/systemd/resolved.conf.d"
	linuxResolvedFile = "localspace-"
	goosDarwin        = "darwin"
	goosLinux         = "linux"
)

// resolverPath is the resolver file of domain; empty on a system localspace does not know how to set up.
func resolverPath(goos, domain string) string {
	switch goos {
	case goosDarwin:
		return macResolverDir + "/" + domain
	case goosLinux:
		return linuxResolvedDir + "/" + linuxResolvedFile + domain + ".conf"
	default:
		return ""
	}
}

// resolverContent is what the resolver file of domain says for a DNS server on 127.0.0.1:port.
func resolverContent(goos, domain string, port int) string {
	p := strconv.Itoa(port)

	if goos == goosDarwin {
		return "nameserver 127.0.0.1\nport " + p + "\n"
	}

	return "[Resolve]\nDNS=127.0.0.1:" + p + "\nDomains=~" + domain + "\n"
}

// resolverSetup is the command that writes the resolver file; empty where localspace cannot tell.
func resolverSetup(goos, domain string, port int) string {
	path := resolverPath(goos, domain)
	if path == "" {
		return ""
	}

	dir := path[:strings.LastIndex(path, "/")]
	write := fmt.Sprintf("sudo mkdir -p %s && printf '%s' | sudo tee %s >/dev/null", dir,
		strings.ReplaceAll(resolverContent(goos, domain, port), "\n", `\n`), path)

	if goos == goosLinux {
		write += " && sudo systemctl restart systemd-resolved"
	}

	return write
}

// resolverMatches reports whether the content of a resolver file sends domain's queries to 127.0.0.1:port: every
// line of what [resolverContent] writes is there, whatever the order, spacing or comments around it.
func resolverMatches(goos, domain string, port int, content string) bool {
	have := map[string]bool{}

	for line := range strings.SplitSeq(content, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			have[strings.Join(strings.Fields(line), " ")] = true
		}
	}

	for want := range strings.SplitSeq(resolverContent(goos, domain, port), "\n") {
		if want != "" && !have[want] {
			return false
		}
	}

	return true
}

// resolverReady reports whether this machine's resolver file for domain points at the DNS server on port.
func resolverReady(goos, domain string, port int) bool {
	path := resolverPath(goos, domain)
	if path == "" {
		return false
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	return resolverMatches(goos, domain, port, string(b))
}
