package server

import (
	"net/http"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"

	"d2rm.local/lilith/internal/config"
)

// lodCandidates lists folders that may hold a Diablo II: LoD 1.13c install:
// the classic installer's registry InstallPath, then common locations.
func lodCandidates() []string {
	var out []string
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, path := range []string{`SOFTWARE\Blizzard Entertainment\Diablo II`, `SOFTWARE\WOW6432Node\Blizzard Entertainment\Diablo II`} {
			k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			if v, _, err := k.GetStringValue("InstallPath"); err == nil && v != "" {
				out = append(out, v)
			}
			k.Close()
		}
	}
	for _, drive := range []string{"C:", "D:", "E:", "F:"} {
		out = append(out, drive+`\Diablo II`, drive+`\Games\Diablo II`, drive+`\Program Files (x86)\Diablo II`)
	}
	return out
}

// d2lodDetectAPI finds a local LoD install (one with d2data.mpq) and makes it
// the map generator's folder.
func (s *HttpServer) d2lodDetectAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	for _, dir := range lodCandidates() {
		if _, err := os.Stat(filepath.Join(dir, "d2data.mpq")); err != nil {
			continue
		}
		config.Lilith.D2LoDPath = filepath.Clean(dir)
		if err := config.SaveLilithConfig(config.Lilith); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"found": true, "folder": config.Lilith.D2LoDPath})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": false})
}
