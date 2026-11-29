package core

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/briandowns/spinner"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	experimental = "lo init is experimental. It writes a first draft of a template;\n" +
		"review it, above all the lines marked # lo init:, before you use it."
	spinnerDelay = 80 * time.Millisecond
	// minStep keeps each step's spinner on screen long enough to read, as reading files takes no time at all.
	minStep = 120 * time.Millisecond
)

// draftProgress prints lo init's steps on stderr, as lo up prints its progress: live on a terminal, a spinner
// turning into ✓ or ?, and plain lines without colors into a pipe or file, with NO_COLOR or --json.
type draftProgress struct {
	w       io.Writer
	live    *liveProgress
	started time.Time
}

type liveProgress struct {
	style   *lipgloss.Renderer
	spinner *spinner.Spinner
}

func newDraftProgress(cmd *cobra.Command) *draftProgress {
	p := &draftProgress{w: cmd.ErrOrStderr()}

	asJSON, _ := cmd.Flags().GetBool("json")
	stderr, isFile := p.w.(*os.File)

	if asJSON || os.Getenv("NO_COLOR") != "" || !isFile || !isTerminal(stderr) || !isTerminal(cmd.OutOrStdout()) {
		return p
	}

	p.live = &liveProgress{
		style:   lipgloss.NewRenderer(stderr),
		spinner: spinner.New(spinner.CharSets[14], spinnerDelay, spinner.WithWriterFile(stderr)),
	}

	return p
}

// isTerminal tells whether w writes to a terminal, where live progress can redraw its line.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)

	return ok && term.IsTerminal(int(f.Fd()))
}

// orange is bright on a dark terminal and a dark amber, readable, on a light one.
func orange() lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FF9F1C"}
}

func (p *draftProgress) warn() {
	if p.live == nil {
		_, _ = fmt.Fprintf(p.w, "experimental: %s\n", experimental)

		return
	}

	s := p.live.style
	title := s.NewStyle().Bold(true).Foreground(orange()).Render("Experimental")
	box := s.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(orange()).Foreground(orange()).Padding(0, 1)
	_, _ = fmt.Fprintln(p.w, box.Render(title+"\n"+experimental))
}

func (p *draftProgress) step(st contract.DraftStep) {
	if st.Status == contract.DraftRunning {
		if p.live != nil {
			p.live.spinner.Suffix = " " + st.Text
			p.live.spinner.Start()
			p.started = time.Now()
		}

		return
	}

	mark := "✓"
	if st.Status == contract.DraftGuess {
		mark = "?"
	}

	if p.live != nil {
		if p.live.spinner.Active() {
			time.Sleep(time.Until(p.started.Add(minStep)))
			p.live.spinner.Stop()
		}

		color := lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
		if st.Status == contract.DraftGuess {
			color = orange()
		}

		mark = p.live.style.NewStyle().Bold(true).Foreground(color).Render(mark)
	}

	_, _ = fmt.Fprintf(p.w, "%s %s\n", mark, st.Text)
}

func (p *draftProgress) stop() {
	if p.live != nil {
		p.live.spinner.Stop()
	}
}
