package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"d2rm.local/lilith/internal/config"
)

// Preflight: checks the game settings and windows before a run and offers
// one-click fixes (recommended settings, resize windows to 1280x720, focus a
// minimized window, unlock-inventory warning, -mod sanity).

type preflightIssue struct {
	Level     string `json:"level"`  // warn / info
	Action    string `json:"action"` // settings / resize / focus / inventory-lock / none
	Title     string `json:"title"`
	TitleEn   string `json:"titleEn"`
	Fix       string `json:"fix"`
	FixEn     string `json:"fixEn"`
	Character string `json:"character,omitempty"`
	PID       uint32 `json:"pid,omitempty"`
}

func issue(level, action, title, fix string) preflightIssue {
	return preflightIssue{Level: level, Action: action, Title: title, TitleEn: title, Fix: fix, FixEn: fix}
}

const botWidth, botHeight = 1280, 720

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// recommendedSettings are written key by key into the player's Settings.json:
// windowed 1280x720, 30 FPS, no VSync, sound off, full-scale rendering.
var recommendedSettings = map[string]any{
	"Window Mode":                  0,
	"Screen Resolution (Windowed)": "1280x720",
	"Resolution Scale":             100,
	"Dynamic Resolution Scaling":   0,
	"Safe Screen Percent":          100,
	"Framerate Cap":                30,
	"VSync":                        0,
	"Master Volume":                0,
	"Music Volume":                 0,
}

func gameSettingsPath() string {
	base := filepath.Join(os.Getenv("USERPROFILE"), "Saved Games", "Diablo II Resurrected")
	if config.Lilith.UseCustomSettings {
		return filepath.Join(base, "mods", "lilith", "Settings.json")
	}
	return filepath.Join(base, "Settings.json")
}

func readGameSettings() (map[string]any, error) {
	b, err := os.ReadFile(gameSettingsPath())
	if err != nil {
		return nil, err
	}
	b = []byte(strings.TrimPrefix(string(b), string(utf8BOM)))
	var m map[string]any
	return m, json.Unmarshal(b, &m)
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func settingsIssues() []preflightIssue {
	m, err := readGameSettings()
	if err != nil {
		return []preflightIssue{issue("info", "none", "Game Settings.json not found",
			"Start Diablo II: Resurrected once so it writes its settings, or apply the recommended settings.")}
	}
	var out []preflightIssue
	if v, ok := num(m["Window Mode"]); ok && v != 0 {
		out = append(out, issue("warn", "settings", "The game is not in Windowed mode", "Use Recommended settings (D2R must be closed)."))
	}
	if v, _ := m["Screen Resolution (Windowed)"].(string); v != "" && v != "1280x720" {
		out = append(out, issue("warn", "settings", fmt.Sprintf("Game option resolution is %s, expected 1280x720", v), "Use Recommended settings (D2R must be closed)."))
	}
	if v, ok := num(m["Resolution Scale"]); ok && v != 100 {
		out = append(out, issue("warn", "settings", fmt.Sprintf("Resolution Scale is %d%%, expected 100%%", int(v)), "Use Recommended settings (D2R must be closed)."))
	}
	if v, ok := num(m["Dynamic Resolution Scaling"]); ok && v != 0 {
		out = append(out, issue("warn", "settings", "Dynamic Resolution Scaling is on", "Use Recommended settings (D2R must be closed)."))
	}
	if v, ok := num(m["Safe Screen Percent"]); ok && v != 100 {
		out = append(out, issue("warn", "settings", fmt.Sprintf("Safe screen area is %d%%, expected 100%%", int(v)), "Use Recommended settings (D2R must be closed)."))
	}
	if v, ok := num(m["VSync"]); ok && v != 0 {
		out = append(out, issue("info", "settings", "VSync is on", "Recommended settings turn it off and cap the game at 30 FPS."))
	}
	return out
}

func clientSize(hwnd windows.HWND) (int, int) {
	var rc win.RECT
	win.GetClientRect(win.HWND(hwnd), &rc)
	return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
}

func (s *HttpServer) windowIssues(character string) []preflightIssue {
	procs, err := getRunningProcesses(s.logger)
	if err != nil {
		return nil
	}
	owner := map[uint32]string{}
	for _, name := range config.OrderedSupervisors() {
		if ctx := s.manager.GetContext(name); ctx != nil && ctx.GameReader != nil && ctx.GameReader.Process != nil {
			owner[ctx.GameReader.Process.GetPID()] = name
		}
	}
	var out []preflightIssue
	for _, p := range procs {
		hwnd := findProcessWindow(p.PID)
		if hwnd == 0 {
			continue
		}
		who := owner[p.PID]
		if win.IsIconic(win.HWND(hwnd)) {
			if character == "" || who == character || who == "" {
				i := issue("warn", "focus", "A game window is minimized; the bot cannot see it", "Restore the window with Focus window.")
				i.PID, i.Character = p.PID, who
				out = append(out, i)
			}
			continue
		}
		if w, h := clientSize(hwnd); w != botWidth || h != botHeight {
			label := fmt.Sprintf("PID %d", p.PID)
			if who != "" {
				label = fmt.Sprintf("%s (PID %d)", who, p.PID)
			}
			i := issue("warn", "resize", fmt.Sprintf("Game window geometry %s: %dx%d, expected 1280x720", label, w, h), "Set 1280x720 resizes the window.")
			i.PID, i.Character = p.PID, who
			out = append(out, i)
		}
	}
	return out
}

var modNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func characterIssues(name string) []preflightIssue {
	cfg, ok := config.GetCharacter(name)
	if !ok {
		return nil
	}
	var out []preflightIssue
	allOpen := len(cfg.Inventory.InventoryLock) > 0
	for _, row := range cfg.Inventory.InventoryLock {
		for _, cell := range row {
			if cell == 0 {
				allOpen = false
			}
		}
	}
	if allOpen {
		i := issue("warn", "inventory-lock", "The entire inventory is unlocked: the bot may sell or stash your items.", "Character settings → Inventory")
		i.Character = name
		out = append(out, i)
	}
	fields := strings.Fields(cfg.CommandLineArgs)
	for i := 0; i+1 < len(fields); i++ {
		if !strings.EqualFold(fields[i], "-mod") {
			continue
		}
		mod := fields[i+1]
		if !modNameRe.MatchString(mod) {
			out = append(out, issue("warn", "none", "Invalid mod name", "Check the -mod argument."))
			continue
		}
		d2r := cfg.D2RPath
		if d2r == "" {
			d2r = config.Lilith.D2RPath
		}
		dir := filepath.Join(d2r, "mods", mod)
		if _, err := os.Stat(dir); err != nil {
			out = append(out, issue("warn", "none", "Mod folder not found: "+dir, "Install the mod or remove the -mod argument."))
		}
	}
	return out
}

func (s *HttpServer) preflightAPI(w http.ResponseWriter, r *http.Request) {
	character := r.URL.Query().Get("characterName")
	issues := settingsIssues()
	issues = append(issues, s.windowIssues(character)...)
	if character != "" {
		issues = append(issues, characterIssues(character)...)
	}
	if issues == nil {
		issues = []preflightIssue{}
	}
	writeJSON(w, http.StatusOK, issues)
}

// applyRecommendedAPI writes the recommended keys into the player's
// Settings.json, keeping every other option and a timestamped backup.
func (s *HttpServer) applyRecommendedAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if procs, err := getRunningProcesses(s.logger); err == nil && len(procs) > 0 {
		http.Error(w, "Close Diablo II: Resurrected first — the game overwrites Settings.json when it exits.", http.StatusConflict)
		return
	}
	backup, err := patchGameSettings(recommendedSettings)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"backup": backup, "path": gameSettingsPath()})
}

func patchGameSettings(values map[string]any) (string, error) {
	path := gameSettingsPath()
	m, err := readGameSettings()
	if err != nil {
		// No settings yet: start from the bundled recommended file.
		b, rerr := os.ReadFile(filepath.Join("config", "Settings.json"))
		if rerr != nil {
			return "", fmt.Errorf("reading %s: %w", path, err)
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), string(utf8BOM))), &m); err != nil {
			return "", err
		}
	}
	backup := ""
	if _, err := os.Stat(path); err == nil {
		backup = path + ".bak-" + time.Now().Format("20060102-150405")
		if err := copyFile(path, backup); err != nil {
			return "", fmt.Errorf("backup failed: %w", err)
		}
	}
	for k, v := range values {
		m[k] = v
	}
	out, err := json.MarshalIndent(m, "", "    ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return backup, os.WriteFile(path, out, 0o644)
}

type resizeResult struct {
	PID       uint32 `json:"pid"`
	Character string `json:"character,omitempty"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Error     string `json:"error,omitempty"`
}

// resizeWindowsAPI sets every game window's client area to 1280x720 and
// stores that resolution in Settings.json for the next start.
func (s *HttpServer) resizeWindowsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	procs, _ := getRunningProcesses(s.logger)
	owner := map[uint32]string{}
	for _, name := range config.OrderedSupervisors() {
		if ctx := s.manager.GetContext(name); ctx != nil && ctx.GameReader != nil && ctx.GameReader.Process != nil {
			owner[ctx.GameReader.Process.GetPID()] = name
		}
	}
	results := []resizeResult{}
	for _, p := range procs {
		hwnd := findProcessWindow(p.PID)
		if hwnd == 0 {
			continue
		}
		res := resizeResult{PID: p.PID, Character: owner[p.PID]}
		bw, bh := clientSize(hwnd)
		res.Before = strconv.Itoa(bw) + "x" + strconv.Itoa(bh)
		h := win.HWND(hwnd)
		if win.IsIconic(h) {
			win.ShowWindow(h, win.SW_RESTORE)
		}
		style := uint32(win.GetWindowLong(h, win.GWL_STYLE))
		exStyle := uint32(win.GetWindowLong(h, win.GWL_EXSTYLE))
		rc := win.RECT{Right: botWidth, Bottom: botHeight}
		adjustWindowRectEx(&rc, style, exStyle)
		var cur win.RECT
		win.GetWindowRect(h, &cur)
		if !win.SetWindowPos(h, 0, cur.Left, cur.Top, rc.Right-rc.Left, rc.Bottom-rc.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE) {
			res.Error = "SetWindowPos failed"
		}
		aw, ah := clientSize(hwnd)
		res.After = strconv.Itoa(aw) + "x" + strconv.Itoa(ah)
		results = append(results, res)
	}
	var settingsErrors []string
	if _, err := patchGameSettings(map[string]any{"Screen Resolution (Windowed)": "1280x720"}); err != nil {
		settingsErrors = append(settingsErrors, err.Error())
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": results, "settingsErrors": settingsErrors})
}

var procAdjustWindowRectEx = windows.NewLazySystemDLL("user32.dll").NewProc("AdjustWindowRectEx")

func adjustWindowRectEx(rc *win.RECT, style, exStyle uint32) {
	_, _, _ = procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(rc)), uintptr(style), 0, uintptr(exStyle))
}

// clientsFocusAPI restores a minimized game window and brings it forward.
func (s *HttpServer) clientsFocusAPI(w http.ResponseWriter, r *http.Request) {
	var hwnd windows.HWND
	if pid, err := strconv.ParseUint(r.URL.Query().Get("pid"), 10, 32); err == nil && pid > 0 {
		hwnd = findProcessWindow(uint32(pid))
	} else if ctx := s.manager.GetContext(r.URL.Query().Get("supervisor")); ctx != nil && ctx.GameReader != nil {
		hwnd = windows.HWND(ctx.GameReader.HWND)
	}
	if hwnd == 0 {
		http.Error(w, "Game window not found", http.StatusNotFound)
		return
	}
	win.ShowWindow(win.HWND(hwnd), win.SW_RESTORE)
	win.SetForegroundWindow(win.HWND(hwnd))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
