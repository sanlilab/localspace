package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
)

// depsFlags are the flags that answer, before it is asked, what to do about services that the selected ones need.
type depsFlags struct{ with, without bool }

func (d *depsFlags) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&d.with, "with-deps", false, "also add the services that the added ones need, with no prompt")
	cmd.Flags().BoolVar(&d.without, "no-deps", false,
		"add the services without the ones that they need, with no prompt, and leave the variables that read those unset")
}

func (d *depsFlags) choice() (contract.Deps, error) {
	switch {
	case d.with && d.without:
		return contract.DepsAsk, contract.Errorf(contract.Invalid, "use --with-deps or --no-deps, not both")
	case d.with:
		return contract.DepsWith, nil
	case d.without:
		return contract.DepsWithout, nil
	}

	return contract.DepsAsk, nil
}

// lift asks the person at the terminal about a refusal that an answer lifts, and records the answer: domains the
// template wants, or services that the selected ones need. It returns nil when the command is ready to try again.
func lift(cmd *cobra.Command, err error, allowDomains *bool, deps *contract.Deps) error {
	if needs, ok := errors.AsType[*contract.NeedsError](err); ok {
		in, interactive := terminal(cmd)
		if !interactive {
			return err
		}

		*deps, err = askDeps(in, cmd.ErrOrStderr(), needs)

		return err
	}

	if err = askDomains(cmd, err); err == nil {
		*allowDomains = true
	}

	return err
}

// askDeps asks whether the services that needs names join the selected ones.
func askDeps(in io.Reader, out io.Writer, needs *contract.NeedsError) (contract.Deps, error) {
	add := strings.Join(needs.Add, " and ")
	_, _ = fmt.Fprintf(out, "%s, which the workspace does not have.\n  1  add %s too\n  2  go on without %s\n"+
		"Choose 1 or 2, or press Enter to cancel: ", needs.Reason(), add, add)

	answer, _ := bufio.NewReader(in).ReadString('\n')

	switch strings.TrimSpace(answer) {
	case "1":
		return contract.DepsWith, nil
	case "2":
		return contract.DepsWithout, nil
	}

	return contract.DepsAsk, contract.Errorf(contract.Conflict, "cancelled")
}
