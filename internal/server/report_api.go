package server

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"d2rm.local/lilith/internal/config"
)

// "Report a problem": bundles the description, the last 2000 lines of the
// character's log and version info into reports\report-<id>.zip, ready to
// attach to an issue. Nothing is uploaded and no config (which can hold
// Battle.net credentials) is included.

const reportLogLines = 2000

func latestCharacterLog(character string) string {
	dir := config.Lilith.LogSaveDirectory
	if dir == "" {
		dir = "logs"
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "Supervisor-log-"+character+"-*.txt"))
	if len(matches) == 0 {
		return ""
	}
	sort.Strings(matches) // timestamped names sort chronologically
	return matches[len(matches)-1]
}

func tailLines(path string, n int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ring := make([]string, 0, n)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if len(ring) == n {
			ring = ring[1:]
		}
		ring = append(ring, sc.Text())
	}
	return ring, sc.Err()
}

func (s *HttpServer) reportAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Character   string `json:"character"`
		Description string `json:"description"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.Character == "" || strings.TrimSpace(body.Description) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose a character and enter a description."})
		return
	}
	logPath := latestCharacterLog(body.Character)
	if logPath == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "There is no log yet for this character."})
		return
	}
	lines, err := tailLines(logPath, reportLogLines)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	id := time.Now().Format("20060102-150405")
	if err := os.MkdirAll("reports", 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	path, _ := filepath.Abs(filepath.Join("reports", "report-"+id+".zip"))
	f, err := os.Create(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	zw := zip.NewWriter(f)
	add := func(name, content string) {
		if fw, err := zw.Create(name); err == nil {
			_, _ = fw.Write([]byte(content))
		}
	}
	add("report.txt", fmt.Sprintf("Lilith %s\nCharacter: %s\nCreated: %s\nLog: %s\n\n%s\n",
		config.Version, body.Character, time.Now().Format(time.RFC3339), filepath.Base(logPath), body.Description))
	add(filepath.Base(logPath), strings.Join(lines, "\r\n"))
	if err := zw.Close(); err != nil {
		f.Close()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	f.Close()
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "path": path})
}

// reportOpenAPI shows the saved report in Explorer.
func (s *HttpServer) reportOpenAPI(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	path, _ := filepath.Abs(filepath.Join("reports", "report-"+filepath.Base(id)+".zip"))
	if _, err := os.Stat(path); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "report not found"})
		return
	}
	_ = exec.Command("explorer.exe", "/select,", path).Start()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
