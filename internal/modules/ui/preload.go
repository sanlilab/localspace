package ui

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"
	"time"
)

// preloadBudget bounds how long index.html waits for its data: a read still running then (Docker slow to answer)
// is left out, and the page loads it itself behind its skeleton.
const preloadBudget = time.Second

// preload is the data a page shows first, written into index.html so its first render needs no request; the events
// stream keeps it current from there.
type preload struct {
	// Seq is the newest event before the data was read: events up to it are already in the data.
	Seq     int64       `json:"seq"`
	Queries []preloaded `json:"queries"`
}

// preloaded is one query's data under the page's query key (keys in dashboard/src/lib/api-client.ts).
type preloaded struct {
	Key  []string `json:"key"`
	Data any      `json:"data"`
}

type loader struct {
	key  []string
	load func(ctx context.Context) (any, error)
}

func load[T any](f func(ctx context.Context) (T, error)) func(ctx context.Context) (any, error) {
	return func(ctx context.Context) (any, error) { return f(ctx) }
}

// The two pages whose path is also the query key of what the layout reads.
const (
	workspacesPage = "workspaces"
	settingsPage   = "settings"
)

// loaders are the reads the page at path starts with: the layout's (workspaces, shared instances, settings for the
// setup banner, which would otherwise push the page down when it lands) and the page's own.
func (a *api) loaders(path string) []loader {
	ls := []loader{
		{[]string{workspacesPage}, load(a.core.List)},
		{[]string{"shared"}, load(a.core.SharedList)},
		{[]string{settingsPage}, load(a.core.Settings)},
	}

	first, rest, _ := strings.Cut(strings.Trim(path, "/"), "/")
	second, _, _ := strings.Cut(rest, "/")

	switch {
	case first == "flow":
		ls = append(ls, loader{[]string{"graph"}, load(a.core.Graph)})
	case first == "new" || first == "templates":
		ls = append(ls, loader{[]string{"templates"}, load(a.core.Templates)})
	case first == "secrets":
		ls = append(ls, loader{[]string{"secrets"}, load(a.core.Secrets)})
	case first == workspacesPage && second != "":
		ls = append(ls, loader{[]string{workspacesPage, second}, func(ctx context.Context) (any, error) {
			return a.core.Get(ctx, second)
		}})
	case first == settingsPage && second == "plugins":
		ls = append(ls, loader{[]string{"plugins"}, load(a.plugins.List)})
	case first == settingsPage && second == "mcp":
		ls = append(ls, loader{[]string{"mcp"}, load(a.mcp.Info)})
	case first == settingsPage && second == "about":
		ls = append(ls, loader{[]string{"about"}, func(ctx context.Context) (any, error) {
			return a.core.About(ctx, false)
		}})
	}

	return ls
}

// preload reads the page's data in parallel within preloadBudget. A read that fails or runs late is left out.
func (a *api) preload(ctx context.Context, path string) preload {
	ctx, cancel := context.WithTimeout(ctx, preloadBudget)
	defer cancel()

	// Read before the data, so an event recorded meanwhile is newer than Seq and still refreshes the page.
	var p preload
	if newest, err := a.core.Events(ctx, -1, 1); err == nil && len(newest) > 0 {
		p.Seq = newest[0].Seq
	}

	ls := a.loaders(path)
	// Buffered, so a read that finishes after the budget does not block.
	done := make(chan preloaded, len(ls))

	for _, l := range ls {
		go func() {
			if v, err := l.load(ctx); err == nil {
				done <- preloaded{Key: l.key, Data: v}
			} else {
				done <- preloaded{}
			}
		}()
	}

	for range ls {
		select {
		case q := <-done:
			if q.Key != nil {
				p.Queries = append(p.Queries, q)
			}
		case <-ctx.Done():
			return p
		}
	}

	return p
}

// withPreload writes p into the page as JSON in a script element the page reads before its first render. Escaping
// <, > and & keeps a value such as "</script>" from ending the element.
func withPreload(page []byte, p preload) ([]byte, error) {
	data, err := json.Marshal(p, jsontext.EscapeForHTML(true))
	if err != nil {
		return nil, err
	}

	tag := slices.Concat([]byte(`<script id="lo-preload" type="application/json">`), data, []byte("</script></head>"))

	return bytes.Replace(page, []byte("</head>"), tag, 1), nil
}
