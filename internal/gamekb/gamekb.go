// Package gamekb — the game knowledge base.
// method surface (internal/gamekb: Search, Section, Page, Export, GameBuild,
// named pages). A small documentation corpus the panel reference pages and
// the AI assistant ground their answers on. Pages are embedded from the
// kb/ directory at build time when present; the built-in set below is the
// seed.
package gamekb

import (
	"strings"
	"sync"
)

// Page is one knowledge-base document.
type Page struct {
	Section string
	Title   string
	Body    string
}

// KB is the knowledge base.
type KB struct {
	mu    sync.RWMutex
	pages []Page
}

// New returns a KB seeded with the built-in pages.
func New() *KB {
	return &KB{pages: seedPages()}
}

// Sections returns the distinct section names in order.
func (k *KB) Sections() []string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	seen := map[string]bool{}
	out := []string{}
	for _, p := range k.pages {
		if !seen[p.Section] {
			seen[p.Section] = true
			out = append(out, p.Section)
		}
	}
	return out
}

// Section returns the pages of one section.
func (k *KB) Section(name string) []Page {
	k.mu.RLock()
	defer k.mu.RUnlock()
	out := []Page{}
	for _, p := range k.pages {
		if p.Section == name {
			out = append(out, p)
		}
	}
	return out
}

// Page returns one page by exact title.
func (k *KB) Page(title string) (Page, bool) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	for _, p := range k.pages {
		if p.Title == title {
			return p, true
		}
	}
	return Page{}, false
}

// Search returns pages whose title or body contains the query
// (case-insensitive).
func (k *KB) Search(query string) []Page {
	k.mu.RLock()
	defer k.mu.RUnlock()
	q := strings.ToLower(query)
	out := []Page{}
	for _, p := range k.pages {
		if strings.Contains(strings.ToLower(p.Title), q) ||
			strings.Contains(strings.ToLower(p.Body), q) {
			out = append(out, p)
		}
	}
	return out
}

// Export returns the full page set (export surface for the panel/AI).
func (k *KB) Export() []Page {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return append([]Page(nil), k.pages...)
}

// GameBuild returns the documented game-build compatibility note.
func (k *KB) GameBuild() string {
	return "D2R 1.6.x (build 93847/94995/95032/95041 per-version offset tables; " +
		"the d2rr profile covers the D2R Reimagined host)"
}

// Add registers a custom page (panel-edited knowledge).
func (k *KB) Add(p Page) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.pages = append(k.pages, p)
}

func seedPages() []Page {
	return []Page{
		{Section: "getting-started", Title: "Attaching to the game",
			Body: "The bot attaches to a RUNNING D2R process by module name " +
				"(d2r.exe on the stock client, d2rloader.exe on the d2rr host). " +
				"The game must be windowed for synthetic input to reach it."},
		{Section: "getting-started", Title: "Key bindings",
			Body: "Class skills used by the character must be bound to F-keys " +
				"matching the in-game configuration. The CheckKeyBindings " +
				"surface lists what is missing."},
		{Section: "runs", Title: "Run ordering",
			Body: "The run order comes from the per-character runs list; a " +
				"sequence file can override it with per-run repeat counts."},
		{Section: "runs", Title: "Terror zones",
			Body: "Terror-zone runs can be filtered by area, skip-on-immunity, " +
				"and can skip all other runs while active."},
		{Section: "packets", Title: "Packet casting",
			Body: "In-process packet casting is available on the STOCK client " +
				"only. The d2rr packed host detects foreign APC injection — " +
				"the caster refuses to initialize there by design."},
		{Section: "items", Title: "Pickit rules",
			Body: "Pickit rules use the NIP syntax evaluated with expr. The " +
				"shipped rules in config/pickit are the reference set."},
	}
}
