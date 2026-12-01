// Package ai is the panel's assistant: provider settings, an OpenAI-compatible
// streaming client with tool calling, conversations, memory notes and
// settings proposals the player confirms. It is advisory: anything that changes
// configuration goes through a proposal the player accepts in the panel.
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/billgraziano/dpapi"
)

// Provider presets (URL and default model) for the OpenAI-compatible APIs.
var Presets = map[string]struct{ URL, Model string }{
	"gemini":     {"https://generativelanguage.googleapis.com/v1beta/openai", "gemini-3.8-flash"},
	"openrouter": {"https://openrouter.ai/api/v1", "openrouter/free"},
	"openai":     {"https://api.openai.com/v1", "gpt-4o-mini"},
	"ollama":     {"http://localhost:11434/v1", "llama3"},
	"litellm":    {"http://localhost:4000/v1", ""},
}

// Settings is the persisted assistant configuration. The key is stored
// DPAPI-encrypted and never returned to the browser.
type Settings struct {
	Provider string `json:"provider"`
	APIURL   string `json:"apiUrl"`
	Model    string `json:"model"`
	Disabled bool   `json:"disabled"`
	HasKey   bool   `json:"hasKey"`
	// KeyBlob is the encrypted key on disk only.
	KeyBlob string `json:"keyBlob,omitempty"`
}

// Public strips secrets for the panel.
func (s Settings) Public() Settings {
	s.KeyBlob = ""
	return s
}

// Store owns everything the assistant persists under config/ai_*.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(configDir string) *Store {
	for _, d := range []string{"ai_conversations", "ai_images", "ai_memory", "ai_proposals", "ai_testruns"} {
		_ = os.MkdirAll(filepath.Join(configDir, d), 0o755)
	}
	return &Store{dir: configDir}
}

func (s *Store) settingsPath() string { return filepath.Join(s.dir, "ai_settings.json") }

func (s *Store) LoadSettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Settings{Provider: "gemini", APIURL: Presets["gemini"].URL, Model: Presets["gemini"].Model, Disabled: true}
	if b, err := os.ReadFile(s.settingsPath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	st.HasKey = st.KeyBlob != "" || st.Provider == "ollama"
	return st
}

// SaveSettings stores new settings. An empty key keeps the saved one unless
// the provider changed (a key never follows to another provider).
func (s *Store) SaveSettings(in Settings, apiKey string) (Settings, error) {
	cur := s.LoadSettings()
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := Presets[in.Provider]; ok {
		if in.APIURL == "" {
			in.APIURL = p.URL
		}
		if in.Model == "" {
			in.Model = p.Model
		}
	}
	in.KeyBlob = cur.KeyBlob
	if in.Provider != cur.Provider {
		in.KeyBlob = ""
	}
	if apiKey != "" {
		enc, err := dpapi.Encrypt(apiKey)
		if err != nil {
			return cur, fmt.Errorf("could not protect the key: %w", err)
		}
		in.KeyBlob = enc
	}
	in.HasKey = in.KeyBlob != "" || in.Provider == "ollama"
	b, _ := json.MarshalIndent(in, "", "  ")
	if err := os.WriteFile(s.settingsPath(), b, 0o600); err != nil {
		return cur, err
	}
	return in, nil
}

func (st Settings) apiKey() string {
	if st.KeyBlob == "" {
		return ""
	}
	k, err := dpapi.Decrypt(st.KeyBlob)
	if err != nil {
		return ""
	}
	return k
}

// Message is an OpenAI chat message.
type Message struct {
	Role       string     `json:"role"`
	Content    any        `json:"content,omitempty"`
	Name       string     `json:"name,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool is an OpenAI function definition.
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

var httpClient = &http.Client{Timeout: 5 * time.Minute}

func endpoint(st Settings, path string) string {
	return strings.TrimRight(st.APIURL, "/") + path
}

func authorize(req *http.Request, st Settings) {
	req.Header.Set("Content-Type", "application/json")
	if k := st.apiKey(); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	if st.Provider == "openrouter" {
		req.Header.Set("X-Title", "Lilith")
	}
}

// ListModels asks the provider for its model ids.
func ListModels(ctx context.Context, st Settings) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(st, "/models"), nil)
	if err != nil {
		return nil, err
	}
	authorize(req, st)
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s, error %d: %s", st.Provider, res.StatusCode, apiError(body))
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		ids = append(ids, m.ID)
	}
	return ids, nil
}

func apiError(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// streamResult is one assistant turn: text plus any tool calls.
type streamResult struct {
	Text      string
	ToolCalls []ToolCall
}

// streamChat sends one streaming completion and forwards text deltas.
func streamChat(ctx context.Context, st Settings, msgs []Message, tools []Tool, onDelta func(string)) (streamResult, error) {
	payload := map[string]any{"model": st.Model, "messages": msgs, "stream": true}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(st, "/chat/completions"), bytes.NewReader(b))
	if err != nil {
		return streamResult{}, err
	}
	authorize(req, st)
	res, err := httpClient.Do(req)
	if err != nil {
		return streamResult{}, err
	}
	defer res.Body.Close()
	recordQuota(res.Header)
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		return streamResult{}, fmt.Errorf("%s, error %d: %s", st.Provider, res.StatusCode, apiError(body))
	}

	var out streamResult
	calls := map[int]*ToolCall{}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil || len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if d.Content != "" {
			out.Text += d.Content
			onDelta(d.Content)
		}
		for _, tc := range d.ToolCalls {
			c, ok := calls[tc.Index]
			if !ok {
				c = &ToolCall{Type: "function"}
				calls[tc.Index] = c
			}
			if tc.ID != "" {
				c.ID = tc.ID
			}
			c.Function.Name += tc.Function.Name
			c.Function.Arguments += tc.Function.Arguments
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return out, err
	}
	for i := 0; i < len(calls); i++ {
		if c, ok := calls[i]; ok {
			if c.ID == "" {
				c.ID = fmt.Sprintf("call_%d", i)
			}
			out.ToolCalls = append(out.ToolCalls, *c)
		}
	}
	return out, nil
}

// Quota is the provider's request allowance, read from the standard
// x-ratelimit-* response headers (nil when the provider sends none).
type Quota struct {
	Remaining int       `json:"remaining"`
	Limit     int       `json:"limit"`
	Reset     string    `json:"reset,omitempty"`
	Updated   time.Time `json:"updated"`
}

var (
	quotaMu   sync.Mutex
	lastQuota *Quota
)

func recordQuota(h http.Header) {
	rem, err1 := strconv.Atoi(h.Get("x-ratelimit-remaining-requests"))
	lim, err2 := strconv.Atoi(h.Get("x-ratelimit-limit-requests"))
	if err1 != nil || err2 != nil || lim <= 0 {
		return
	}
	quotaMu.Lock()
	lastQuota = &Quota{Remaining: rem, Limit: lim, Reset: h.Get("x-ratelimit-reset-requests"), Updated: time.Now()}
	quotaMu.Unlock()
}

// CurrentQuota returns the last observed request allowance.
func CurrentQuota() *Quota {
	quotaMu.Lock()
	defer quotaMu.Unlock()
	if lastQuota == nil {
		return nil
	}
	q := *lastQuota
	return &q
}
