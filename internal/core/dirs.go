package core

import (
	"cmp"
	"context"
	"path/filepath"
	"strings"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/template"
)

// readTemplate is [template.Load] with the clones of the template's repos placed on this machine; see placeClones.
func (c *Core) readTemplate(dir, file string, mode template.Mode) (template.Template, contract.TemplateReport, error) {
	t, report, err := template.Load(dir, file, mode, c.kinds())
	c.placeClones(filepath.Base(dir), t)

	return t, report, err
}

// placeClones gives each repo of t, the template called name, that has a URL and no path the directory of its clone:
// the repository's name in the clone directory of the template, else of the machine, else repos/ in the home.
func (c *Core) placeClones(name string, t template.Template) {
	var root string

	for repo, r := range t.Repos {
		if r.URL == "" || r.Path != "" {
			continue
		}

		if root == "" {
			root = cmp.Or(c.dirSettings().ReposOf(name), c.defaultRepos())
		}

		r.Path = filepath.Join(root, source.ParseRemote(r.URL).Name)
		t.Repos[repo] = r
	}
}

// worktreesRoot is where localspace makes the worktrees of the owner in dirName, made from the template called tmpl:
// the worktree directory of the template, else of the machine, else worktrees/ in the home.
func (c *Core) worktreesRoot(tmpl, dirName string) string {
	return filepath.Join(cmp.Or(c.dirSettings().WorktreesOf(tmpl), c.defaultWorktrees()), dirName)
}

func (c *Core) defaultRepos() string     { return filepath.Join(c.home, "repos") }
func (c *Core) defaultWorktrees() string { return filepath.Join(c.home, "worktrees") }

// dirSettings are the dirs settings as they are now: config.yaml, read again so that a lo ui serve or lo mcp that
// runs for days follows a change made in the dashboard or by hand.
func (c *Core) dirSettings() config.DirSettings {
	c.proxyMu.RLock()
	file, mem := c.configFile, c.settings.Dirs
	c.proxyMu.RUnlock()

	if file != "" {
		if s, err := config.LoadFile(file); err == nil {
			return s.Dirs
		}
	}

	return mem
}

// dirsConfig is the dirs settings as the settings page shows them.
func (c *Core) dirsConfig() contract.DirsConfig {
	d := c.dirSettings()
	templates := make(map[string]contract.TemplateDirs, len(d.Templates))

	for name, t := range d.Templates {
		templates[name] = contract.TemplateDirs(t)
	}

	return contract.DirsConfig{
		Repos: d.Repos, Worktrees: d.Worktrees, Templates: templates,
		DefaultRepos: c.defaultRepos(), DefaultWorktrees: c.defaultWorktrees(),
	}
}

// SetDirs implements [contract.Core]. A template whose two directories are empty is dropped.
func (c *Core) SetDirs(ctx context.Context, in contract.DirsConfig) (contract.Settings, error) {
	set := config.DirSettings{Repos: strings.TrimSpace(in.Repos), Worktrees: strings.TrimSpace(in.Worktrees)}

	for name, t := range in.Templates {
		dirs := config.TemplateDirs{Repos: strings.TrimSpace(t.Repos), Worktrees: strings.TrimSpace(t.Worktrees)}
		if dirs == (config.TemplateDirs{}) {
			continue
		}

		if strings.TrimSpace(name) == "" {
			return contract.Settings{}, contract.Errorf(contract.Invalid, "a template needs a name")
		}

		if set.Templates == nil {
			set.Templates = map[string]config.TemplateDirs{}
		}

		set.Templates[name] = dirs
	}

	expanded, err := set.Expanded()
	if err != nil {
		return contract.Settings{}, contract.Errorf(contract.Invalid, "%w", err)
	}

	if err = config.SaveDirs(set); err != nil {
		return contract.Settings{}, err
	}

	c.proxyMu.Lock()
	c.settings.Dirs = expanded
	c.proxyMu.Unlock()

	return c.Settings(ctx)
}
