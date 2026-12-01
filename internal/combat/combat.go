// Package combat — the skill-command registry.
// method surface (internal/combat: Register/Lookup/LookupByID/All/Run/Validate/
// CheckMissingKeyBindings/ResolveBuffSkills/commandFor/executeCommand). It is
// the layer the packet-casting useFor{EntitySkills,SkillSelection} toggles and
// the character classes plug into.
package combat

import (
	"fmt"
	"sort"
	"sync"
)

// Command is one registered skill command (a class-specific attack pattern).
type Command struct {
	ID      string
	Name    string
	Class   string // character class it belongs to ("" = all)
	Left    int    // left skill id (0 = none)
	Right   int    // right skill id (0 = none)
	Enabled bool
}

// Registry holds the command table.
type Registry struct {
	mu       sync.RWMutex
	commands map[string]Command
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{commands: map[string]Command{}}
}

// Register adds or replaces a command.
func (r *Registry) Register(c Command) error {
	if c.ID == "" {
		return fmt.Errorf("command id required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands[c.ID] = c
	return nil
}

// Lookup finds a command by id.
func (r *Registry) Lookup(id string) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.commands[id]
	return c, ok
}

// LookupByID is the numeric alias used by the packet layer (skill id -> first
// matching command with that skill on either hand).
func (r *Registry) LookupByID(skillID int) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, c := range r.commands {
		if c.Left == skillID || c.Right == skillID {
			return c, true
		}
	}
	return Command{}, false
}

// All returns the commands sorted by id.
func (r *Registry) All() []Command {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Command, 0, len(r.commands))
	for _, c := range r.commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// CheckMissingKeyBindings returns the skills used by enabled commands that
// are missing from the provided bound set.
func (r *Registry) CheckMissingKeyBindings(bound map[int]bool) []int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	missing := map[int]bool{}
	for _, c := range r.commands {
		if !c.Enabled {
			continue
		}
		if c.Left != 0 && !bound[c.Left] {
			missing[c.Left] = true
		}
		if c.Right != 0 && !bound[c.Right] {
			missing[c.Right] = true
		}
	}
	out := make([]int, 0, len(missing))
	for id := range missing {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// ResolveBuffSkills returns the left/right buff skills of the enabled
// commands (the pre-run buffing set).
func (r *Registry) ResolveBuffSkills() (left, right []int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, c := range r.commands {
		if !c.Enabled {
			continue
		}
		if c.Left != 0 {
			left = append(left, c.Left)
		}
		if c.Right != 0 {
			right = append(right, c.Right)
		}
	}
	sort.Ints(left)
	sort.Ints(right)
	return left, right
}

// Validate reports whether every registered command is coherent (non-empty
// id, at least one skill set).
func (r *Registry) Validate() error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, c := range r.commands {
		if c.ID == "" || (c.Left == 0 && c.Right == 0) {
			return fmt.Errorf("invalid command %q: needs an id and at least one skill", c.ID)
		}
	}
	return nil
}

// Run dispatches a command through the executor hook (the character class
// supplies the actual cast logic; the registry handles the lookup + guard).
func (r *Registry) Run(id string, exec func(Command) error) error {
	c, ok := r.Lookup(id)
	if !ok {
		return fmt.Errorf("command %q not registered", id)
	}
	if !c.Enabled {
		return fmt.Errorf("command %q disabled", id)
	}
	return exec(c)
}

// commandFor is the internal lookup used by executeCommand.
func (r *Registry) commandFor(id string) (Command, error) {
	c, ok := r.Lookup(id)
	if !ok {
		return Command{}, fmt.Errorf("command %q not registered", id)
	}
	return c, nil
}

// executeCommand is the internal dispatch entry (Run wraps it with the
// enabled guard).
func (r *Registry) executeCommand(id string, exec func(Command) error) error {
	c, err := r.commandFor(id)
	if err != nil {
		return err
	}
	return exec(c)
}
