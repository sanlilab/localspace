package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/schollz/progressbar/v3"
	"github.com/spf13/cobra"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	updateBarWidth = 30
	// updateBarEvery keeps a fast download from redrawing the line more often than an eye can follow.
	updateBarEvery = 50 * time.Millisecond
	updateDone     = 100
)

// updateBar draws how far an update is, as one line on stderr that the result then replaces. Into a pipe or file, or
// with --json, it draws nothing.
type updateBar struct {
	bar *progressbar.ProgressBar
}

func newUpdateBar(cmd *cobra.Command) *updateBar {
	asJSON, _ := cmd.Flags().GetBool("json")
	if asJSON || !isTerminal(cmd.ErrOrStderr()) {
		return &updateBar{}
	}

	color := os.Getenv("NO_COLOR") == ""
	theme := progressbar.Theme{Saucer: "█", SaucerPadding: "░", BarStart: " ", BarEnd: " "}

	if color {
		theme.Saucer = "[green]█[reset]"
	}

	return &updateBar{bar: progressbar.NewOptions(updateDone,
		progressbar.OptionSetWriter(cmd.ErrOrStderr()),
		progressbar.OptionEnableColorCodes(color),
		progressbar.OptionSetTheme(theme),
		progressbar.OptionSetWidth(updateBarWidth),
		progressbar.OptionSetElapsedTime(false),
		progressbar.OptionSetPredictTime(false),
		progressbar.OptionThrottle(updateBarEvery),
		progressbar.OptionUseANSICodes(true),
	)}
}

// show draws the update at p.
func (b *updateBar) show(p contract.UpdateProgress) {
	if b.bar == nil {
		return
	}

	// Describe draws the line at once, so it goes after Set.
	_ = b.bar.Set(p.Percent)
	b.bar.Describe(fmt.Sprintf("%-24s", updateStepText(p.Step)))
}

// clear takes the bar off the screen, so the result, or the error, starts on a clean line.
func (b *updateBar) clear() {
	if b.bar != nil && b.bar.IsStarted() {
		_ = b.bar.Clear()
	}
}

// updateStepText says what an update does at step.
func updateStepText(step contract.UpdateStep) string {
	switch step {
	case contract.UpdateDownload:
		return "Downloading"
	case contract.UpdateCheck:
		return "Checking the download"
	case contract.UpdateInstall:
		return "Installing"
	case contract.UpdatePlugins:
		return "Updating the plugins"
	case contract.UpdateRestart:
		return "Restarting the dashboard"
	}

	return string(step)
}
