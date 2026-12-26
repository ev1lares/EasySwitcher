// Package config stores the settings next to the executable, so that
// everything the app creates stays inside its install folder.
//
// Settings are copy-on-write: Get returns an immutable snapshot that is safe
// to read from any goroutine (the keyboard hook reads it on every word) and
// never allocates; Update clones, modifies and publishes a new snapshot.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// App is a program in which auto-switching is disabled.
type App struct {
	Name string `json:"name"` // executable base name, e.g. Code.exe
	Path string `json:"path,omitempty"`
}

// Settings is the whole persisted state. Treat a snapshot from Get as
// read-only; modify only inside Update.
type Settings struct {
	Enabled      bool            `json:"enabled"`
	Autostart    bool            `json:"autostart"`
	Sound        bool            `json:"sound"`
	Langs        map[string]bool `json:"langs"` // EN, RU, UK
	DetectGames  bool            `json:"detectGames"`
	Words        []string        `json:"words"`        // exceptions, lower case, sorted
	Apps         []App           `json:"apps"`         // manual program exclusions
	GamesAllowed []string        `json:"gamesAllowed"` // detected games where typing support is wanted
	NoUpdates    bool            `json:"noUpdates"`    // true = do not check for updates (zero value keeps checking on)

	wordSet map[string]struct{}
}

// Default returns first-run settings.
func Default() Settings {
	s := Settings{
		Enabled:     true,
		Autostart:   true,
		Sound:       true,
		Langs:       map[string]bool{"EN": true, "RU": true, "UK": true},
		DetectGames: true,
	}
	s.finalize()
	return s
}

func (s *Settings) finalize() {
	if s.Langs == nil {
		s.Langs = map[string]bool{"EN": true, "RU": true, "UK": true}
	}
	s.wordSet = make(map[string]struct{}, len(s.Words))
	for _, w := range s.Words {
		s.wordSet[w] = struct{}{}
	}
}

func (s *Settings) clone() *Settings {
	c := *s
	c.Langs = make(map[string]bool, len(s.Langs))
	for k, v := range s.Langs {
		c.Langs[k] = v
	}
	c.Words = append([]string(nil), s.Words...)
	c.Apps = append([]App(nil), s.Apps...)
	c.GamesAllowed = append([]string(nil), s.GamesAllowed...)
	return &c
}

// Store is a thread-safe settings file.
type Store struct {
	mu   sync.Mutex // serialises writers
	path string
	cur  atomic.Pointer[Settings]
}

// Open loads (or creates in memory) the settings file at path.
func Open(path string) *Store {
	st := &Store{path: path}
	s := Default()
	if b, err := os.ReadFile(path); err == nil {
		var loaded Settings
		if json.Unmarshal(b, &loaded) == nil {
			s = loaded
			for i, w := range s.Words {
				s.Words[i] = NormWord(w)
			}
			s.finalize()
		}
	}
	st.cur.Store(&s)
	return st
}

// Get returns the current immutable snapshot.
func (st *Store) Get() *Settings { return st.cur.Load() }

func (st *Store) write(s *Settings) {
	_ = os.MkdirAll(filepath.Dir(st.path), 0o755)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	tmp := st.path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		if os.Rename(tmp, st.path) != nil {
			_ = os.Remove(tmp)
		}
	}
}

// Update applies f to a copy, publishes it and saves it.
func (st *Store) Update(f func(*Settings)) {
	st.mu.Lock()
	defer st.mu.Unlock()
	c := st.cur.Load().clone()
	f(c)
	c.finalize()
	st.cur.Store(c)
	st.write(c)
}

// Save writes the current state (used for first-run defaults).
func (st *Store) Save() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.write(st.cur.Load())
}

// NormWord lower-cases and trims an exception word.
func NormWord(w string) string { return strings.ToLower(strings.TrimSpace(w)) }

// AddWord adds an exception word.
func (s *Settings) AddWord(w string) {
	w = NormWord(w)
	if w == "" {
		return
	}
	for _, x := range s.Words {
		if x == w {
			return
		}
	}
	s.Words = append(s.Words, w)
	sort.Strings(s.Words)
}

// RemoveWord removes an exception word.
func (s *Settings) RemoveWord(w string) {
	w = NormWord(w)
	out := s.Words[:0]
	for _, x := range s.Words {
		if x != w {
			out = append(out, x)
		}
	}
	s.Words = out
}

// HasWord reports whether w (lower case) is an exception.
func (s *Settings) HasWord(w string) bool {
	_, ok := s.wordSet[w]
	return ok
}

// AddApp adds a program by path or by bare executable name.
func (s *Settings) AddApp(pathOrName string) {
	pathOrName = strings.TrimSpace(pathOrName)
	if pathOrName == "" {
		return
	}
	name, path := pathOrName, ""
	if i := strings.LastIndexAny(pathOrName, `\/`); i >= 0 {
		name, path = pathOrName[i+1:], pathOrName
	}
	for _, a := range s.Apps {
		if strings.EqualFold(a.Name, name) {
			return
		}
	}
	s.Apps = append(s.Apps, App{Name: name, Path: path})
}

// RemoveApp removes a program by executable name.
func (s *Settings) RemoveApp(name string) {
	out := s.Apps[:0]
	for _, a := range s.Apps {
		if !strings.EqualFold(a.Name, name) {
			out = append(out, a)
		}
	}
	s.Apps = out
}

// HasApp reports whether the executable base name is excluded.
func (s *Settings) HasApp(name string) bool {
	for _, a := range s.Apps {
		if strings.EqualFold(a.Name, name) {
			return true
		}
	}
	return false
}

// GameAllowed reports whether the user opted out of the game guard for dir.
func (s *Settings) GameAllowed(dir string) bool {
	for _, x := range s.GamesAllowed {
		if strings.EqualFold(x, dir) {
			return true
		}
	}
	return false
}

// SetGameAllowed toggles the opt-out for a detected game folder.
func (s *Settings) SetGameAllowed(dir string, allowed bool) {
	out := s.GamesAllowed[:0]
	for _, x := range s.GamesAllowed {
		if !strings.EqualFold(x, dir) {
			out = append(out, x)
		}
	}
	s.GamesAllowed = out
	if allowed {
		s.GamesAllowed = append(s.GamesAllowed, dir)
	}
}
