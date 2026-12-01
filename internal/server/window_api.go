package server

import (
	"io"
	"net/http"
	"os"

	"github.com/lxn/win"
)

func (s *HttpServer) registerWindowAPI() {
	http.HandleFunc("/api/window/restore", s.windowRestoreAPI)
	http.HandleFunc("/api/preflight", s.preflightAPI)
	http.HandleFunc("/api/preflight/apply-recommended", s.applyRecommendedAPI)
	http.HandleFunc("/api/preflight/resize-windows", s.resizeWindowsAPI)
	http.HandleFunc("/api/clients/focus", s.clientsFocusAPI)
}

// windowRestoreAPI un-minimizes a character's game window and brings it forward.
func (s *HttpServer) windowRestoreAPI(w http.ResponseWriter, r *http.Request) {
	ctx := s.manager.GetContext(r.URL.Query().Get("supervisor"))
	if ctx == nil || ctx.GameReader == nil || ctx.GameReader.HWND == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no game window for that character"})
		return
	}
	win.ShowWindow(ctx.GameReader.HWND, win.SW_RESTORE)
	win.SetForegroundWindow(ctx.GameReader.HWND)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
