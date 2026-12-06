package config

import (
	"bytes"
	"os"
	"sync"

	"github.com/sanlilab/localspace/internal/contract"
)

// Live is the machine settings as they are now: what config.yaml says at each read of them. A lo that runs for days,
// such as lo ui serve, lo mcp or the supervisor, so follows a change made by hand, in the dashboard or by another lo,
// with no restart.
//
// A file that says nothing leaves the settings as they are: one that does not load, such as one saved halfway
// through an edit, and one that is gone or empty, which is how a file looks for a moment while an editor saves it.
type Live struct {
	// file is config.yaml; empty when no file backs the settings.
	file string

	mu sync.Mutex
	// text is the content of the file as it was last read; nil while there was no file.
	text     []byte
	settings Settings
}

// Open returns the settings of the file at file, which need not exist; see [LoadFile].
func Open(file string) (*Live, error) {
	text, err := read(file)
	if err != nil {
		return nil, err
	}

	s, err := parse(file, text)
	if err != nil {
		return nil, err
	}

	return &Live{file: file, text: text, settings: s}, nil
}

// Fixed returns settings that no file backs, such as a test's: only a save changes them, and it writes nothing.
func Fixed(s Settings) *Live {
	return &Live{settings: s}
}

// File is config.yaml, whether it exists or not; empty when no file backs the settings.
func (l *Live) File() string {
	return l.file
}

// Get returns the settings as they are now. They are for reading: a caller that changes a list or a map in them
// copies it first.
func (l *Live) Get() Settings {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.refresh()

	return l.settings
}

// SaveProxy makes p the proxy section. In the file every other section stays, with its comments.
func (l *Live) SaveProxy(p ProxySettings) error {
	return l.save("proxy", p, func(s *Settings) { s.Proxy = p })
}

// SaveMCP makes m the mcp section, as [Live.SaveProxy] does the proxy's.
func (l *Live) SaveMCP(m MCPSettings) error {
	return l.save("mcp", m, func(s *Settings) { s.MCP = m })
}

// SaveDNS makes d the dns section, as [Live.SaveProxy] does the proxy's.
func (l *Live) SaveDNS(d DNSSettings) error {
	return l.save("dns", d, func(s *Settings) { s.DNS = d })
}

// SaveUsage makes u the usage section, as [Live.SaveProxy] does the proxy's.
func (l *Live) SaveUsage(u UsageSettings) error {
	return l.save("usage", u, func(s *Settings) { s.Usage = u })
}

// SaveNotify makes n the notify section, as [Live.SaveProxy] does the proxy's.
func (l *Live) SaveNotify(n NotifySettings) error {
	return l.save("notify", n, func(s *Settings) { s.Notify = n })
}

// SaveContextPattern makes pattern the context_pattern key, as [Live.SaveProxy] does the proxy section.
func (l *Live) SaveContextPattern(pattern string) error {
	return l.save("context_pattern", pattern, func(s *Settings) { s.ContextPattern = pattern })
}

// SaveDirs makes d the dirs section, as [Live.SaveProxy] does the proxy's. The file keeps a leading ~/ as d has it.
func (l *Live) SaveDirs(d DirSettings) error {
	expanded, err := d.Expanded()
	if err != nil {
		return contract.Errorf(contract.Invalid, "%w", err)
	}

	return l.save("dirs", d, func(s *Settings) { s.Dirs = expanded })
}

// save writes v as the top-level key of the file, when there is one, and sets it in the settings in force.
func (l *Live) save(key string, v any, set func(*Settings)) error {
	// Before the lock: the write waits for another lo that saves, and a read of the settings must not wait with it.
	if l.file != "" {
		if err := saveSection(l.file, key, v); err != nil {
			return err
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	// The next read takes all of the file; this holds until then, and for as long as the file does not load.
	set(&l.settings)

	return nil
}

// refresh reads the settings again when the file says something else than it last did.
func (l *Live) refresh() {
	if l.file == "" {
		return
	}

	// The content tells a change, not the size and the time of the file: those are the same for two saves of one
	// length within one tick of the filesystem's clock.
	text, err := os.ReadFile(l.file)
	if err != nil || len(text) == 0 || bytes.Equal(text, l.text) {
		return
	}

	l.text = text

	s, err := parse(l.file, text)
	if err != nil {
		return
	}

	l.settings = s
}
