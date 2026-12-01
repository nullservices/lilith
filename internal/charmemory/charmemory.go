// Package charmemory — the per-character "charm memory" store, reimplemented
// (profile-memory store
// with path/load/save/insert, Propose/Confirm/Reject/Select/Add/Delete/List/
// change). It backs the panel's character-charm management flow and the AI
// assistant's character proposals.
//
// Semantics (ours): the store holds a character's kept-charm inventory state
// plus proposed layouts. A proposal (from the panel or the AI assistant) is
// staged via Propose, then Confirmed (applied to the live state) or Rejected.
// Persistence is a JSON file per character under the store directory.
package charmemory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// CharmEntry is one charm record in the character's kept set.
type CharmEntry struct {
	ID        string    `json:"id"`
	Slot      string    `json:"slot"` // inventory/cube/stash
	ItemClass string    `json:"itemClass"`
	ItemName  string    `json:"itemName"`
	Quality   string    `json:"quality"`
	Notes     string    `json:"notes,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Proposal is a staged layout change awaiting confirmation.
type Proposal struct {
	ID        string       `json:"id"`
	Proposed  []CharmEntry `json:"proposed"`
	Reason    string       `json:"reason,omitempty"`
	CreatedAt time.Time    `json:"createdAt"`
}

// Memory is the per-character store.
type Memory struct {
	mu        sync.RWMutex
	path      string
	Character string     `json:"character"`
	Kept      []CharmEntry `json:"kept"`
	Proposals []Proposal  `json:"proposals"`
}

// Path returns the store file path.
func (m *Memory) Path() string { return m.path }

// Load reads the store from its path (missing file = empty store).
func (m *Memory) Load(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.path = path
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return json.Unmarshal(data, m)
}

// Save writes the store atomically (tmp file + rename).
func (m *Memory) Save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

// List returns the kept charms sorted by slot then name.
func (m *Memory) List() []CharmEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := append([]CharmEntry(nil), m.Kept...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Slot != out[j].Slot {
			return out[i].Slot < out[j].Slot
		}
		return out[i].ItemName < out[j].ItemName
	})
	return out
}

// Insert adds a kept entry (dedup on ID).
func (m *Memory) Insert(e CharmEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, k := range m.Kept {
		if k.ID == e.ID {
			m.Kept[i] = e
			return
		}
	}
	e.UpdatedAt = time.Now()
	m.Kept = append(m.Kept, e)
}

// Add is an alias for Insert (panel-facing naming).
func (m *Memory) Add(e CharmEntry) { m.Insert(e) }

// Delete removes a kept entry by ID.
func (m *Memory) Delete(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, k := range m.Kept {
		if k.ID == id {
			m.Kept = append(m.Kept[:i], m.Kept[i+1:]...)
			return
		}
	}
}

// Change updates a kept entry's mutable fields by ID.
func (m *Memory) Change(id string, mutate func(*CharmEntry)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.Kept {
		if m.Kept[i].ID == id {
			mutate(&m.Kept[i])
			m.Kept[i].UpdatedAt = time.Now()
			return
		}
	}
}

// Propose stages a proposal.
func (m *Memory) Propose(id string, proposed []CharmEntry, reason string) Proposal {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := Proposal{ID: id, Proposed: proposed, Reason: reason, CreatedAt: time.Now()}
	m.Proposals = append(m.Proposals, p)
	return p
}

// Select returns the proposal with the given ID.
func (m *Memory) Select(id string) (Proposal, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.Proposals {
		if p.ID == id {
			return p, true
		}
	}
	return Proposal{}, false
}

// Confirm applies a proposal's entries to the kept set and drops the proposal.
func (m *Memory) Confirm(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.Proposals {
		if p.ID != id {
			continue
		}
		for _, e := range p.Proposed {
			e.UpdatedAt = time.Now()
			replaced := false
			for j, k := range m.Kept {
				if k.ID == e.ID {
					m.Kept[j] = e
					replaced = true
					break
				}
			}
			if !replaced {
				m.Kept = append(m.Kept, e)
			}
		}
		m.Proposals = append(m.Proposals[:i], m.Proposals[i+1:]...)
		return true
	}
	return false
}

// Reject drops a proposal without applying it.
func (m *Memory) Reject(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.Proposals {
		if p.ID == id {
			m.Proposals = append(m.Proposals[:i], m.Proposals[i+1:]...)
			return true
		}
	}
	return false
}
