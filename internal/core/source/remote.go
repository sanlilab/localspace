package source

import (
	"context"
	"net/url"
	"path"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
)

// providers are the hosts whose repository pages are https://<host>/<owner>/<name>.
func providerOf(host string) string {
	switch host {
	case "github.com":
		return "github"
	case "gitlab.com":
		return "gitlab"
	case "bitbucket.org":
		return "bitbucket"
	}

	return ""
}

// ParseRemote reads a remote URL in any form git accepts: https://host/owner/repo(.git), ssh://user@host/owner/repo,
// the scp-like user@host:owner/repo, or a local path.
func ParseRemote(remote string) contract.Remote {
	remote = strings.TrimSpace(remote)
	host, rest := "", remote

	switch u, err := url.Parse(remote); {
	case err == nil && u.Host != "":
		host, rest = u.Hostname(), u.Path
	case !strings.HasPrefix(remote, "/") && strings.Contains(remote, ":"):
		// scp-like: [user@]host:path, which has no scheme
		before, after, _ := strings.Cut(remote, ":")
		if _, h, ok := strings.Cut(before, "@"); ok {
			before = h
		}

		host, rest = before, after
	}

	rest = strings.TrimSuffix(strings.Trim(rest, "/"), ".git")
	r := contract.Remote{Name: path.Base(rest)}

	if host == "" {
		return r
	}

	r.Owner = path.Dir(rest)
	if r.Owner == "." {
		r.Owner = ""
	}

	r.Provider = providerOf(host)
	if r.Provider == "" {
		return r
	}

	r.URL = "https://" + host + "/" + rest
	if r.Provider == "github" && r.Owner != "" {
		r.Avatar = "https://github.com/" + r.Owner + ".png?size=80"
	}

	return r
}

// RemoteOf is the origin remote of the repository at dir; a repository without one is known by its directory's name.
func RemoteOf(ctx context.Context, dir string) contract.Remote {
	out, err := (repoGit{dir: dir}).run(ctx, "remote", "get-url", "origin")
	if err != nil || out == "" {
		return contract.Remote{Name: path.Base(dir)}
	}

	return ParseRemote(out)
}
