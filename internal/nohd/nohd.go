// Package nohd installs and removes the third-party "No HD" graphics mod for a
// character (game launched with -mod nohd: about 1 GB per window instead of 3 GB).
// Every change is recorded in a per-character state file so removal restores
// exactly what installation changed.
package nohd

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"d2rm.local/lilith/internal/config"
)

const ModName = "nohd"

// Step ids (i18n keys nohd.<id>).
const (
	StepCheck            = "check"
	StepCopy             = "copy"
	StepArguments        = "arguments"
	StepSettings         = "settings"
	StepRecommended      = "recommended"
	StepBattleNet        = "battlenet"
	StepRestoreBattleNet = "restore_battlenet"
	StepRestoreSettings  = "restore_settings"
	StepRestoreArguments = "restore_arguments"
	StepRestoreCopied    = "restore_copied"
	StepRemoveFiles      = "remove_files"
	StepState            = "state"
)

// Result statuses.
const (
	Done    = "done"
	Skipped = "skipped"
	Failed  = "error"
	Manual  = "manual"
)

type Step struct {
	ID string `json:"id"`
}

type Result struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Status is the /api/nohd/status response.
type Status struct {
	Status          string `json:"status"` // not_installed / installed / installed_not_launching
	Managed         bool   `json:"managed"`
	ManualBattleNet bool   `json:"manual_battlenet"`
	Arguments       string `json:"arguments"`
	ClassicMode     bool   `json:"classic_mode"`
}

// state records what an installation changed.
type state struct {
	InstalledAt     time.Time `json:"installed_at"`
	CopiedMod       bool      `json:"copied_mod"`
	PrevArguments   string    `json:"prev_arguments"`
	PrevClassicMode bool      `json:"prev_classic_mode"`
	CopiedFiles     []string  `json:"copied_files"`
	BattleNetPrev   *string   `json:"battlenet_prev,omitempty"`
	ManualBattleNet bool      `json:"manual_battlenet"`
}

var modArg = regexp.MustCompile(`(?i)(^|\s)-mod\s+(\S+)`)

// HasModArg reports whether the arguments launch the No HD mod.
func HasModArg(args string) bool {
	for _, m := range modArg.FindAllStringSubmatch(args, -1) {
		if strings.EqualFold(m[2], ModName) {
			return true
		}
	}
	return false
}

func otherMod(args string) string {
	for _, m := range modArg.FindAllStringSubmatch(args, -1) {
		if !strings.EqualFold(m[2], ModName) {
			return m[2]
		}
	}
	return ""
}

func gamePath(cfg *config.CharacterCfg) string {
	if cfg.D2RPath != "" {
		return cfg.D2RPath
	}
	return config.Lilith.D2RPath
}

func modDir(cfg *config.CharacterCfg) string {
	return filepath.Join(gamePath(cfg), "mods", ModName)
}

func installed(cfg *config.CharacterCfg) bool {
	_, err := os.Stat(filepath.Join(modDir(cfg), ModName+".mpq"))
	return err == nil
}

func statePath(supervisor string) string {
	return filepath.Join("config", supervisor, "nohd.json")
}

func loadState(supervisor string) (*state, bool) {
	b, err := os.ReadFile(statePath(supervisor))
	if err != nil {
		return &state{}, false
	}
	var s state
	if json.Unmarshal(b, &s) != nil {
		return &state{}, false
	}
	return &s, true
}

func saveState(supervisor string, s *state) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath(supervisor), b, 0o644)
}

// GetStatus reports the mod state for a character.
func GetStatus(supervisor string) (Status, error) {
	cfg, ok := config.GetCharacter(supervisor)
	if !ok {
		return Status{}, errors.New("unknown character")
	}
	st, managed := loadState(supervisor)
	out := Status{Status: "not_installed", Managed: managed, ManualBattleNet: st.ManualBattleNet,
		Arguments: cfg.CommandLineArgs, ClassicMode: cfg.ClassicMode}
	if installed(cfg) {
		out.Status = "installed"
		if !HasModArg(cfg.CommandLineArgs) {
			out.Status = "installed_not_launching"
		}
	}
	return out, nil
}

// Plan lists the installation steps for a source archive or folder.
func Plan(supervisor, source string) ([]Step, error) {
	if _, ok := config.GetCharacter(supervisor); !ok {
		return nil, errors.New("unknown character")
	}
	if _, err := resolveSource(source); err != nil {
		return nil, err
	}
	return []Step{{StepCheck}, {StepCopy}, {StepArguments}, {StepSettings}, {StepRecommended}, {StepBattleNet}}, nil
}

// modSource is a validated mod location: a folder holding nohd.mpq, or a zip.
type modSource struct {
	dir string // folder that contains nohd.mpq (folder sources)
	zip string // archive path (zip sources)
}

// resolveSource accepts a .zip, the unpacked mod folder, or any file inside it
// (such as modinfo.json) and finds the folder that holds nohd.mpq.
func resolveSource(source string) (modSource, error) {
	source = strings.Trim(strings.TrimSpace(source), `"`)
	fi, err := os.Stat(source)
	if err != nil {
		return modSource{}, fmt.Errorf("source not found: %s", source)
	}
	if !fi.IsDir() && strings.EqualFold(filepath.Ext(source), ".zip") {
		zr, err := zip.OpenReader(source)
		if err != nil {
			return modSource{}, fmt.Errorf("cannot open archive: %w", err)
		}
		defer zr.Close()
		for _, f := range zr.File {
			if strings.Contains(strings.ToLower(filepath.ToSlash(f.Name)), ModName+".mpq/") {
				return modSource{zip: source}, nil
			}
		}
		return modSource{}, errors.New("the archive does not contain " + ModName + ".mpq")
	}
	dir := source
	if !fi.IsDir() {
		dir = filepath.Dir(source)
	}
	for d := dir; ; d = filepath.Dir(d) {
		if strings.EqualFold(filepath.Base(d), ModName+".mpq") {
			return modSource{dir: filepath.Dir(d)}, nil
		}
		if _, err := os.Stat(filepath.Join(d, ModName+".mpq")); err == nil {
			return modSource{dir: d}, nil
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return modSource{}, errors.New("no " + ModName + ".mpq folder found at that path")
}

// Install runs the plan and records every change.
func Install(supervisor, source string) []Result {
	cfg, ok := config.GetCharacter(supervisor)
	if !ok {
		return []Result{{ID: StepCheck, Status: Failed, Detail: "unknown character"}}
	}
	st, _ := loadState(supervisor)
	var out []Result
	add := func(id, status, detail string) { out = append(out, Result{ID: id, Status: status, Detail: detail}) }

	src, err := resolveSource(source)
	if err != nil {
		add(StepCheck, Failed, err.Error())
		return out
	}
	add(StepCheck, Done, "")

	if installed(cfg) {
		add(StepCopy, Skipped, "")
	} else if err := copyMod(src, modDir(cfg)); err != nil {
		add(StepCopy, Failed, err.Error())
		return out
	} else {
		st.CopiedMod = true
		add(StepCopy, Done, "")
	}

	if m := otherMod(cfg.CommandLineArgs); m != "" {
		add(StepArguments, Failed, "the launch arguments already name another mod: "+m)
	} else {
		if st.InstalledAt.IsZero() {
			st.PrevArguments, st.PrevClassicMode = cfg.CommandLineArgs, cfg.ClassicMode
		}
		if !HasModArg(cfg.CommandLineArgs) {
			cfg.CommandLineArgs = strings.TrimSpace(cfg.CommandLineArgs + " -mod " + ModName)
		}
		cfg.ClassicMode = true
		if err := config.SaveSupervisorConfig(supervisor, cfg); err != nil {
			add(StepArguments, Failed, err.Error())
		} else {
			add(StepArguments, Done, "")
		}
	}

	copied, err := copyMissingSettings()
	st.CopiedFiles = append(st.CopiedFiles, copied...)
	if err != nil {
		add(StepSettings, Failed, err.Error())
	} else if len(copied) == 0 {
		add(StepSettings, Skipped, "")
	} else {
		add(StepSettings, Done, "")
	}

	if config.Lilith.UseCustomSettings {
		add(StepRecommended, Skipped, "")
	} else if err := applyRecommended(); err != nil {
		add(StepRecommended, Failed, err.Error())
	} else {
		add(StepRecommended, Done, "")
	}

	switch prev, status, detail := setBattleNetArgs(true); status {
	case Done:
		st.BattleNetPrev = prev
		st.ManualBattleNet = false
		add(StepBattleNet, Done, "")
	case Manual:
		st.ManualBattleNet = true
		add(StepBattleNet, Manual, detail)
	default:
		add(StepBattleNet, status, detail)
	}

	st.InstalledAt = time.Now()
	if err := saveState(supervisor, st); err != nil {
		add(StepState, Failed, err.Error())
	} else {
		add(StepState, Done, "")
	}
	return out
}

// Remove undoes an installation recorded in the state file.
func Remove(supervisor string) []Result {
	cfg, ok := config.GetCharacter(supervisor)
	if !ok {
		return []Result{{ID: StepState, Status: Failed, Detail: "unknown character"}}
	}
	st, managed := loadState(supervisor)
	var out []Result
	add := func(id, status, detail string) { out = append(out, Result{ID: id, Status: status, Detail: detail}) }

	if st.BattleNetPrev != nil {
		if err := restoreBattleNetArgs(*st.BattleNetPrev); err != nil {
			add(StepRestoreBattleNet, Failed, err.Error())
		} else {
			add(StepRestoreBattleNet, Done, "")
		}
	} else {
		add(StepRestoreBattleNet, Skipped, "")
	}

	add(StepRestoreSettings, Skipped, "")

	if managed {
		cfg.CommandLineArgs, cfg.ClassicMode = st.PrevArguments, st.PrevClassicMode
	} else {
		cfg.CommandLineArgs = stripModArg(cfg.CommandLineArgs)
	}
	if err := config.SaveSupervisorConfig(supervisor, cfg); err != nil {
		add(StepRestoreArguments, Failed, err.Error())
	} else {
		add(StepRestoreArguments, Done, "")
	}

	removed := 0
	for _, f := range st.CopiedFiles {
		if os.Remove(f) == nil {
			removed++
		}
	}
	if removed > 0 {
		add(StepRestoreCopied, Done, "")
	} else {
		add(StepRestoreCopied, Skipped, "")
	}

	if installed(cfg) {
		dst := modDir(cfg) + ".removed-" + time.Now().Format("20060102-150405")
		if err := os.Rename(modDir(cfg), dst); err != nil {
			add(StepRemoveFiles, Failed, err.Error())
		} else {
			add(StepRemoveFiles, Done, dst)
		}
	} else {
		add(StepRemoveFiles, Skipped, "")
	}

	if err := os.Remove(statePath(supervisor)); err != nil && !os.IsNotExist(err) {
		add(StepState, Failed, err.Error())
	} else {
		add(StepState, Done, "")
	}
	return out
}

// Toggle switches HD on/off for the next game start (dashboard HD switch).
// Errors carry reason codes: not_installed, other_mod, battlenet.
func Toggle(supervisor string, noHD bool) error {
	cfg, ok := config.GetCharacter(supervisor)
	if !ok {
		return errors.New("unknown character")
	}
	if noHD {
		if !installed(cfg) {
			return errors.New("not_installed")
		}
		if otherMod(cfg.CommandLineArgs) != "" {
			return errors.New("other_mod")
		}
		if !HasModArg(cfg.CommandLineArgs) {
			cfg.CommandLineArgs = strings.TrimSpace(cfg.CommandLineArgs + " -mod " + ModName)
		}
		cfg.ClassicMode = true
	} else {
		cfg.CommandLineArgs = stripModArg(cfg.CommandLineArgs)
	}
	if err := config.SaveSupervisorConfig(supervisor, cfg); err != nil {
		return err
	}
	if _, status, _ := setBattleNetArgs(noHD); status == Failed {
		return errors.New("battlenet")
	}
	return nil
}

func copyMod(src modSource, dst string) error {
	if src.zip != "" {
		return extractMod(src.zip, dst)
	}
	return copyTree(filepath.Join(src.dir, ModName+".mpq"), filepath.Join(dst, ModName+".mpq"))
}

func extractMod(archive, dst string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		i := strings.Index(strings.ToLower(name), ModName+".mpq/")
		if i < 0 || f.FileInfo().IsDir() {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(name[i:]))
		if !strings.HasPrefix(filepath.Clean(target), filepath.Clean(dst)+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFile(target, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		return writeFile(target, f)
	})
}

func writeFile(path string, r io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func savedGamesDir() string {
	return filepath.Join(os.Getenv("USERPROFILE"), "Saved Games", "Diablo II Resurrected")
}

// copyMissingSettings seeds the mod's save folder with the main Settings.json
// so the No HD client starts with the player's settings (missing files only).
func copyMissingSettings() ([]string, error) {
	src := filepath.Join(savedGamesDir(), "Settings.json")
	dst := filepath.Join(savedGamesDir(), "mods", ModName, "Settings.json")
	if _, err := os.Stat(dst); err == nil {
		return nil, nil
	}
	in, err := os.Open(src)
	if err != nil {
		return nil, nil // nothing to copy
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return nil, err
	}
	if err := writeFile(dst, in); err != nil {
		return nil, err
	}
	return []string{dst}, nil
}

// applyRecommended writes the bot's game settings into the mod save folder.
func applyRecommended() error {
	tpl, err := os.ReadFile(filepath.Join("config", "Settings.json"))
	if err != nil {
		return nil
	}
	dst := filepath.Join(savedGamesDir(), "mods", ModName, "Settings.json")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, tpl, 0o644)
}

func battleNetConfigPath() string {
	return filepath.Join(os.Getenv("APPDATA"), "Battle.net", "Battle.net.config")
}

func battleNetRunning() bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafeSizeofProcessEntry)
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), "Battle.net.exe") {
			return true
		}
	}
	return false
}

// setBattleNetArgs adds/removes -mod nohd in Battle.net's D2R (osi) launch
// arguments. Returns the previous value, a status and a detail.
func setBattleNetArgs(enable bool) (*string, string, string) {
	path := battleNetConfigPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, Skipped, ""
	}
	if battleNetRunning() {
		return nil, Manual, ""
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, Failed, err.Error()
	}
	games, _ := doc["Games"].(map[string]any)
	if games == nil {
		games = map[string]any{}
		doc["Games"] = games
	}
	osi, _ := games["osi"].(map[string]any)
	if osi == nil {
		osi = map[string]any{}
		games["osi"] = osi
	}
	prev, _ := osi["AdditionalLaunchArguments"].(string)
	next := prev
	if enable && !HasModArg(prev) {
		next = strings.TrimSpace(prev + " -mod " + ModName)
	}
	if !enable {
		next = stripModArg(prev)
	}
	if next == prev {
		return &prev, Done, ""
	}
	osi["AdditionalLaunchArguments"] = next
	out, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return nil, Failed, err.Error()
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return nil, Failed, err.Error()
	}
	return &prev, Done, ""
}

func restoreBattleNetArgs(prev string) error {
	if battleNetRunning() {
		return errors.New("close Battle.net and try again")
	}
	raw, err := os.ReadFile(battleNetConfigPath())
	if err != nil {
		return nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	games, _ := doc["Games"].(map[string]any)
	if games == nil {
		return nil
	}
	osi, _ := games["osi"].(map[string]any)
	if osi == nil {
		return nil
	}
	osi["AdditionalLaunchArguments"] = prev
	out, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(battleNetConfigPath(), out, 0o644)
}

// stripModArg removes "-mod nohd" from launch arguments.
func stripModArg(args string) string {
	parts := strings.Fields(args)
	kept := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		if strings.EqualFold(parts[i], "-mod") && i+1 < len(parts) && strings.EqualFold(parts[i+1], ModName) {
			i++
			continue
		}
		kept = append(kept, parts[i])
	}
	return strings.Join(kept, " ")
}
