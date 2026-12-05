package core

import (
	"context"
	"fmt"
	"regexp"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// contextPattern is the context_pattern setting as it is now: config.yaml, read again so that a process that runs
// for days follows a change made in the dashboard or by hand.
func (c *Core) contextPattern() string {
	c.proxyMu.RLock()
	file, mem := c.configFile, c.settings.ContextPattern
	c.proxyMu.RUnlock()

	if file != "" {
		if s, err := config.LoadFile(file); err == nil {
			return s.ContextPattern
		}
	}

	return mem
}

// branchContext is the development context a worktree workspace on branch gets: the first match of the
// context_pattern setting in the branch name, empty when there is no pattern, no match, or a match that is not a
// context.
func (c *Core) branchContext(branch string) string {
	pattern := c.contextPattern()
	if pattern == "" {
		return ""
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}

	found := re.FindString(branch)
	if checkContext(found) != nil {
		return ""
	}

	return found
}

// SetContext implements [contract.Core].
func (c *Core) SetContext(ctx context.Context, cfg contract.ContextConfig) (contract.Settings, error) {
	if err := config.ValidateContextPattern(cfg.Pattern); err != nil {
		return contract.Settings{}, contract.Errorf(contract.Invalid, "%w", err)
	}

	if err := config.SaveContextPattern(cfg.Pattern); err != nil {
		return contract.Settings{}, err
	}

	c.proxyMu.Lock()
	c.settings.ContextPattern = cfg.Pattern
	c.proxyMu.Unlock()

	return c.Settings(ctx)
}

// checkContext refuses a development context that cannot be written on one line of a view: only letters, digits and
// . _ - hold.
func checkContext(value string) error {
	if value != "" && !contextValue.MatchString(value) {
		return contract.Errorf(contract.Invalid,
			"%q is not a context: use letters, digits, '.', '_' and '-', starting with a letter or digit", value)
	}

	return nil
}

var contextValue = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// contextResult is the result of a lo set that only changed the context of workspace row.
func (c *Core) contextResult(ctx context.Context, row db.Workspace) (contract.SetResult, error) {
	ws, err := c.Get(ctx, row.Name)

	return contract.SetResult{Workspace: ws, Warnings: []string{}}, err
}

// setContext records the development context of workspace row. Services that run keep the sources they resolved
// when they started; the next start resolves them again.
func (c *Core) setContext(ctx context.Context, row db.Workspace, value string) error {
	if err := checkContext(value); err != nil {
		return err
	}

	if err := c.store.Q().SetWorkspaceContext(ctx, db.SetWorkspaceContextParams{
		Context: value, UpdatedAt: now(), ID: row.ID,
	}); err != nil {
		return fmt.Errorf("record the context of %s: %w", row.Name, err)
	}

	return nil
}
