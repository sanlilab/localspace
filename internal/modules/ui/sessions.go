package ui

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"
)

// A browser signs in to the dashboard once and then carries a session: a random secret that the page keeps in its
// own storage and sends with each request (sessionHeader, sessionProtocol), of which the server keeps only a hash. The install token opens a session only for a request made on this machine, as `lo ui`
// does; another machine signs in with a one-time code from `lo ui code`. A session lasts sessionTTL from its last
// use, is kept in a file so that it outlives a restart of the server, and ends when it is revoked, which also closes
// its open streams and terminals.
const (
	sessionTTL = 30 * 24 * time.Hour
	codeTTL    = 5 * time.Minute
	// touchEvery is how old the last use recorded in the file may be before a request writes it again.
	touchEvery  = time.Hour
	secretBytes = 32
	codeBytes   = 16
	idLength    = 12
)

// SessionInfo is one signed-in browser, as `lo ui sessions` lists it.
type SessionInfo struct {
	ID       string    `json:"id"`
	Host     string    `json:"host"`
	Agent    string    `json:"agent"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	Expires  time.Time `json:"expires"`
}

// SignInCode is what `lo ui code` gets: a one-time code and when it stops working.
type SignInCode struct {
	Code    string    `json:"code"`
	Expires time.Time `json:"expires"`
}

type storedSession struct {
	SessionInfo `json:",inline"`

	Hash string `json:"hash"`
	// saved is the last use the file records.
	saved time.Time
}

// sessions are the dashboard's sign-ins: the install token, the sessions it and the codes opened, the codes not yet
// used, and the requests each session has open.
type sessions struct {
	mu sync.Mutex
	// file keeps the sessions across restarts; empty keeps them in memory only.
	file string
	// tokenFile receives a rotated token; empty keeps it in memory only.
	tokenFile string
	token     string
	now       func() time.Time
	byHash    map[string]*storedSession
	codes     map[string]time.Time
	open      map[string]map[uint64]context.CancelFunc
	nextOpen  uint64
}

func newSessions(file, tokenFile, token string, now func() time.Time) *sessions {
	if now == nil {
		now = time.Now
	}

	s := &sessions{
		file: file, tokenFile: tokenFile, token: token, now: now,
		byHash: map[string]*storedSession{}, codes: map[string]time.Time{},
		open: map[string]map[uint64]context.CancelFunc{},
	}

	s.load()

	return s
}

func hashOf(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate a secret: %w", err)
	}

	return hex.EncodeToString(b), nil
}

// load reads the sessions file, dropping expired sessions; a file that is missing or unreadable means none.
func (s *sessions) load() {
	if s.file == "" {
		return
	}

	b, err := os.ReadFile(s.file)
	if err != nil {
		return
	}

	var list []*storedSession
	if json.Unmarshal(b, &list) != nil {
		return
	}

	now := s.now()

	for _, st := range list {
		if st.Expires.After(now) {
			st.saved = st.LastSeen
			s.byHash[st.Hash] = st
		}
	}
}

// replaceFile writes b to file through a temporary file and a rename, so a reader sees the old content or the new,
// never a part. One writer at a time: the server, under its lock.
func replaceFile(file string, b []byte) error {
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	if err := os.Rename(tmp, file); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}

	return nil
}

// save writes the sessions file. The caller holds mu.
func (s *sessions) save() error {
	if s.file == "" {
		return nil
	}

	list := slices.SortedFunc(maps.Values(s.byHash), func(a, b *storedSession) int {
		return a.Created.Compare(b.Created)
	})

	b, err := json.Marshal(list)
	if err != nil {
		return fmt.Errorf("encode the sessions: %w", err)
	}

	if err = replaceFile(s.file, b); err != nil {
		return err
	}

	for _, st := range list {
		st.saved = st.LastSeen
	}

	return nil
}

// tokenMatches reports whether token is the install token.
func (s *sessions) tokenMatches(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}

// newCode makes a one-time sign-in code.
func (s *sessions) newCode() (SignInCode, error) {
	code, err := randomHex(codeBytes)
	if err != nil {
		return SignInCode{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for h, exp := range s.codes {
		if !exp.After(now) {
			delete(s.codes, h)
		}
	}

	expires := now.Add(codeTTL)
	s.codes[hashOf(code)] = expires

	return SignInCode{Code: code, Expires: expires}, nil
}

// useCode reports whether code is a code not used yet and not expired, and uses it up.
func (s *sessions) useCode(code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	h := hashOf(code)
	exp, ok := s.codes[h]
	delete(s.codes, h)

	return ok && exp.After(s.now())
}

// create opens a session for a browser that signed in through host, and returns its secret.
func (s *sessions) create(host, agent string) (string, error) {
	secret, err := randomHex(secretBytes)
	if err != nil {
		return "", err
	}

	h := hashOf(secret)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.byHash[h] = &storedSession{
		ID: h[:idLength], Host: host, Agent: agent, Created: now, LastSeen: now, Expires: now.Add(sessionTTL), Hash: h,
	}

	return secret, s.save()
}

// use finds the session secret opens and extends it; ok is false for no session, an expired one or a revoked one.
func (s *sessions) use(secret string) (string, bool) {
	if secret == "" {
		return "", false
	}

	h := hashOf(secret)

	s.mu.Lock()
	defer s.mu.Unlock()

	st, ok := s.byHash[h]
	now := s.now()

	if !ok || !st.Expires.After(now) {
		return "", false
	}

	st.LastSeen, st.Expires = now, now.Add(sessionTTL)
	if now.Sub(st.saved) >= touchEvery {
		_ = s.save() // a failed write loses only the time of the last use
	}

	return h, true
}

// track registers cancel as an open request of the session with hash h, ended when the session is revoked; the
// caller calls the returned function when the request ends. It refuses a session that is gone: a revoke between
// use and track would otherwise leave the request running.
func (s *sessions) track(h string, cancel context.CancelFunc) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.byHash[h]; !ok {
		return nil, false
	}

	s.nextOpen++
	n := s.nextOpen

	if s.open[h] == nil {
		s.open[h] = map[uint64]context.CancelFunc{}
	}

	s.open[h][n] = cancel

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		delete(s.open[h], n)

		if len(s.open[h]) == 0 {
			delete(s.open, h)
		}
	}, true
}

// list returns the sessions, oldest first.
func (s *sessions) list() []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	out := []SessionInfo{}

	for _, st := range s.byHash {
		if st.Expires.After(now) {
			out = append(out, st.SessionInfo)
		}
	}

	slices.SortFunc(out, func(a, b SessionInfo) int { return a.Created.Compare(b.Created) })

	return out
}

// revoke ends the session with id, or every session when id is empty, and closes their open requests; it returns
// how many it ended.
func (s *sessions) revoke(id string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := 0

	for h, st := range s.byHash {
		if id != "" && st.ID != id {
			continue
		}

		delete(s.byHash, h)

		for _, cancel := range s.open[h] {
			cancel()
		}

		delete(s.open, h)

		n++
	}

	return n, s.save()
}

// rotate replaces the install token and ends every session.
func (s *sessions) rotate() error {
	token, err := randomHex(tokenBytes)
	if err != nil {
		return err
	}

	if s.tokenFile != "" {
		if err = os.WriteFile(s.tokenFile, []byte(token), fileMode); err != nil {
			return fmt.Errorf("write %s: %w", s.tokenFile, err)
		}
	}

	s.mu.Lock()
	s.token = token
	clear(s.codes)
	s.mu.Unlock()

	_, err = s.revoke("")

	return err
}
