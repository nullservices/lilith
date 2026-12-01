package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Conversation is one saved chat.
type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Character string    `json:"character"`
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
	Messages  []Message `json:"messages"`
}

// Summary is the conversation list entry.
type Summary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Character string    `json:"character"`
	Updated   time.Time `json:"updated"`
}

// Proposal is a change the assistant suggests; nothing is applied until the
// player accepts it in the panel.
type Proposal struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"` // settings / pickit / new_character / test_run
	Character string          `json:"character"`
	Summary   string          `json:"summary"`
	Payload   json.RawMessage `json:"payload"`
	Status    string          `json:"status"` // pending / accepted / declined / reverted
	Created   time.Time       `json:"created"`
	Backup    json.RawMessage `json:"backup,omitempty"`
}

// JournalEntry records an assistant action.
type JournalEntry struct {
	Time   time.Time `json:"time"`
	Tool   string    `json:"tool"`
	Detail string    `json:"detail"`
}

// Event is one server-sent event of a chat stream.
type Event struct {
	Type           string          `json:"type"` // delta / tool_call / tool_result / error / done
	ConversationID string          `json:"conversation_id,omitempty"`
	Delta          string          `json:"delta,omitempty"`
	ToolCall       *ToolCall       `json:"tool_call,omitempty"`
	ToolResult     *ToolResultView `json:"tool_result,omitempty"`
	Error          string          `json:"error,omitempty"`
	Detail         string          `json:"detail,omitempty"`
}

type ToolResultView struct {
	ToolCallID string `json:"tool_call_id"`
	Name       string `json:"name"`
	Content    string `json:"content"`
}

// Hooks give the assistant read access to the bot and a way to queue
// proposals; the server supplies them.
type Hooks struct {
	Tools   []Tool
	Execute func(ctx context.Context, character, name string, args map[string]any) (string, error)
	Names   func() []string // configured characters, for direct commands
}

// Assistant runs chats against the configured provider.
type Assistant struct {
	Store *Store
	Hooks Hooks

	mu      sync.Mutex
	journal []JournalEntry
}

func New(store *Store, hooks Hooks) *Assistant {
	store.loadWatch()
	return &Assistant{Store: store, Hooks: hooks}
}

func (a *Assistant) record(tool, detail string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.journal = append(a.journal, JournalEntry{Time: time.Now(), Tool: tool, Detail: detail})
	if len(a.journal) > 200 {
		a.journal = a.journal[len(a.journal)-200:]
	}
}

// Journal returns the action journal, newest first.
func (a *Assistant) Journal() []JournalEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]JournalEntry, len(a.journal))
	for i, e := range a.journal {
		out[len(a.journal)-1-i] = e
	}
	return out
}

// ---------- conversations ----------

func (s *Store) convPath(id string) string {
	return filepath.Join(s.dir, "ai_conversations", filepath.Base(id)+".json")
}

func (s *Store) LoadConversation(id string) (*Conversation, error) {
	b, err := os.ReadFile(s.convPath(id))
	if err != nil {
		return nil, err
	}
	var c Conversation
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) SaveConversation(c *Conversation) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(s.convPath(c.ID), b, 0o644)
}

func (s *Store) DeleteConversation(id string) error {
	return os.Remove(s.convPath(id))
}

// ListConversations returns summaries, newest first, optionally matching q.
func (s *Store) ListConversations(q string) []Summary {
	files, _ := filepath.Glob(filepath.Join(s.dir, "ai_conversations", "*.json"))
	out := []Summary{}
	q = strings.ToLower(strings.TrimSpace(q))
	for _, f := range files {
		c, err := s.LoadConversation(strings.TrimSuffix(filepath.Base(f), ".json"))
		if err != nil {
			continue
		}
		if q != "" && !conversationMatches(c, q) {
			continue
		}
		out = append(out, Summary{ID: c.ID, Title: c.Title, Character: c.Character, Updated: c.Updated})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

func conversationMatches(c *Conversation, q string) bool {
	if strings.Contains(strings.ToLower(c.Title), q) {
		return true
	}
	for _, m := range c.Messages {
		if s, ok := m.Content.(string); ok && strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}

// ---------- memory ("remember: …") ----------

func (s *Store) memoryPath(character string) string {
	if character == "" {
		character = "_global"
	}
	return filepath.Join(s.dir, "ai_memory", filepath.Base(character)+".json")
}

func (s *Store) Memory(character string) []string {
	var notes []string
	if b, err := os.ReadFile(s.memoryPath(character)); err == nil {
		_ = json.Unmarshal(b, &notes)
	}
	return notes
}

func (s *Store) Remember(character, note string) error {
	notes := append(s.Memory(character), note)
	b, _ := json.MarshalIndent(notes, "", "  ")
	return os.WriteFile(s.memoryPath(character), b, 0o644)
}

// ---------- proposals ----------

func (s *Store) proposalPath(id string) string {
	return filepath.Join(s.dir, "ai_proposals", filepath.Base(id)+".json")
}

func (s *Store) SaveProposal(p *Proposal) error {
	b, _ := json.MarshalIndent(p, "", "  ")
	return os.WriteFile(s.proposalPath(p.ID), b, 0o644)
}

func (s *Store) LoadProposal(id string) (*Proposal, error) {
	b, err := os.ReadFile(s.proposalPath(id))
	if err != nil {
		return nil, err
	}
	var p Proposal
	return &p, json.Unmarshal(b, &p)
}

// NewProposal stores a pending proposal and returns it.
func (s *Store) NewProposal(kind, character, summary string, payload any) (*Proposal, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	p := &Proposal{ID: uuid.NewString(), Kind: kind, Character: character, Summary: summary, Payload: raw, Status: "pending", Created: time.Now()}
	return p, s.SaveProposal(p)
}

// ---------- chat ----------

const systemPrompt = `You are the Lilith assistant, built into an open-source Diablo II: Resurrected bot panel.
Help the player with botting, builds, itemization, runs and character management.
Use the tools to read live data instead of guessing. You cannot change settings directly:
use the propose_* tools; the player reviews and accepts every proposal in the panel.
Answer in the player's language, concisely, with Markdown where it helps.`

// Chat answers one prompt, streaming events through emit. It runs the tool
// loop (up to 6 rounds) and saves the conversation.
func (a *Assistant) Chat(ctx context.Context, convID, character, prompt, imageDataURL string, emit func(Event)) error {
	if reply, ok := a.direct(ctx, prompt, character); ok {
		emit(Event{Type: "delta", Delta: reply})
		return nil
	}
	st := a.Store.LoadSettings()
	if st.Disabled {
		return errors.New("the assistant is disabled in its settings")
	}
	if !st.HasKey && !IsACPProvider(st.Provider) {
		return errors.New("no API key: add one in the assistant settings")
	}

	if note, ok := strings.CutPrefix(strings.TrimSpace(prompt), "remember:"); ok {
		if err := a.Store.Remember(character, strings.TrimSpace(note)); err != nil {
			return err
		}
		a.record("remember", strings.TrimSpace(note))
	}

	conv, err := a.Store.LoadConversation(convID)
	if err != nil || convID == "" {
		title := prompt
		if len(title) > 60 {
			title = title[:60] + "…"
		}
		conv = &Conversation{ID: uuid.NewString(), Title: title, Character: character, Created: time.Now()}
	}
	emit(Event{Type: "meta", ConversationID: conv.ID})

	var userContent any = prompt
	if imageDataURL != "" {
		userContent = []map[string]any{
			{"type": "text", "text": prompt},
			{"type": "image_url", "image_url": map[string]string{"url": imageDataURL}},
		}
	}
	conv.Messages = append(conv.Messages, Message{Role: "user", Content: userContent})

	sys := systemPrompt
	if character != "" {
		sys += "\nThe player is looking at the character: " + character + "."
	}
	if notes := append(a.Store.Memory(""), a.Store.Memory(character)...); len(notes) > 0 {
		sys += "\nNotes the player asked you to remember:\n- " + strings.Join(notes, "\n- ")
	}
	msgs := append([]Message{{Role: "system", Content: sys}}, conv.Messages...)

	if IsACPProvider(st.Provider) {
		text, err := a.acpTurn(ctx, st.Provider, character, sys, conv, emit)
		if err != nil {
			return err
		}
		conv.Messages = append(conv.Messages, Message{Role: "assistant", Content: text})
		conv.Updated = time.Now()
		return a.Store.SaveConversation(conv)
	}

	for round := 0; round < 6; round++ {
		res, err := streamChat(ctx, st, msgs, a.Hooks.Tools, func(d string) {
			emit(Event{Type: "delta", Delta: d, ConversationID: conv.ID})
		})
		if err != nil {
			return err
		}
		turn := Message{Role: "assistant", Content: res.Text, ToolCalls: res.ToolCalls}
		msgs = append(msgs, turn)
		conv.Messages = append(conv.Messages, turn)
		if len(res.ToolCalls) == 0 {
			break
		}
		for i := range res.ToolCalls {
			tc := res.ToolCalls[i]
			emit(Event{Type: "tool_call", ToolCall: &tc, ConversationID: conv.ID})
			var args map[string]any
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			out, err := a.Hooks.Execute(ctx, character, tc.Function.Name, args)
			if err != nil {
				out = "error: " + err.Error()
			}
			a.record(tc.Function.Name, truncate(tc.Function.Arguments, 200))
			emit(Event{Type: "tool_result", ConversationID: conv.ID, ToolResult: &ToolResultView{ToolCallID: tc.ID, Name: tc.Function.Name, Content: truncate(out, 4000)}})
			result := Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name, Content: out}
			msgs = append(msgs, result)
			conv.Messages = append(conv.Messages, result)
		}
	}
	conv.Updated = time.Now()
	if err := a.Store.SaveConversation(conv); err != nil {
		return fmt.Errorf("conversation not saved: %w", err)
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// acpTurn answers through a local CLI agent. The agent cannot call Lilith's
// tools, so the prompt carries the system prompt, the bot state, the
// character's status and the recent conversation.
func (a *Assistant) acpTurn(ctx context.Context, provider, character, sys string, conv *Conversation, emit func(Event)) (string, error) {
	var b strings.Builder
	b.WriteString(sys)
	b.WriteString("\n\nYou cannot run tools; answer from the data below. To change settings, tell the player which values to change.\n")
	for _, t := range []struct{ name, title string }{{"get_bot_state", "Bot state"}, {"get_character_status", "Character status"}, {"get_run_statistics", "Run statistics"}} {
		if a.Hooks.Execute == nil {
			break
		}
		if out, err := a.Hooks.Execute(ctx, character, t.name, map[string]any{"character": character}); err == nil {
			b.WriteString("\n## " + t.title + "\n" + truncate(out, 3000) + "\n")
		}
	}
	b.WriteString("\n## Conversation\n")
	start := max(0, len(conv.Messages)-12)
	for _, m := range conv.Messages[start:] {
		if text, ok := m.Content.(string); ok && (m.Role == "user" || m.Role == "assistant") && text != "" {
			b.WriteString(m.Role + ": " + truncate(text, 2000) + "\n")
		}
	}
	var out strings.Builder
	err := acpPrompt(ctx, provider, b.String(), func(d string) {
		out.WriteString(d)
		emit(Event{Type: "delta", Delta: d, ConversationID: conv.ID})
	})
	return out.String(), err
}
