package server

import (
	"encoding/json"
	"net/http"

	"d2rm.local/lilith/internal/nohd"
	"d2rm.local/lilith/internal/utils"
)

func (s *HttpServer) registerNoHDAPI() {
	http.HandleFunc("/api/nohd/status", s.nohdStatusAPI)
	http.HandleFunc("/api/nohd/plan", s.nohdPlanAPI)
	http.HandleFunc("/api/nohd/install", s.nohdInstallAPI)
	http.HandleFunc("/api/nohd/remove", s.nohdRemoveAPI)
	http.HandleFunc("/api/nohd/browse", s.nohdBrowseAPI)
	http.HandleFunc("/api/nohd/toggle", s.nohdToggleAPI)
}

type nohdRequest struct {
	Character string `json:"character"`
	Source    string `json:"source"`
	Enabled   bool   `json:"enabled"`
	Kind      string `json:"kind"`
}

func decodeNoHD(w http.ResponseWriter, r *http.Request) (nohdRequest, bool) {
	var req nohdRequest
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return req, false
	}
	return req, true
}

func (s *HttpServer) nohdStatusAPI(w http.ResponseWriter, r *http.Request) {
	st, err := nohd.GetStatus(r.URL.Query().Get("character"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *HttpServer) nohdPlanAPI(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeNoHD(w, r)
	if !ok {
		return
	}
	plan, err := nohd.Plan(req.Character, req.Source)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *HttpServer) nohdInstallAPI(w http.ResponseWriter, r *http.Request) {
	if req, ok := decodeNoHD(w, r); ok {
		writeJSON(w, http.StatusOK, nohd.Install(req.Character, req.Source))
	}
}

func (s *HttpServer) nohdRemoveAPI(w http.ResponseWriter, r *http.Request) {
	if req, ok := decodeNoHD(w, r); ok {
		writeJSON(w, http.StatusOK, nohd.Remove(req.Character))
	}
}

func (s *HttpServer) nohdBrowseAPI(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeNoHD(w, r)
	if !ok {
		return
	}
	var path string
	var err error
	if req.Kind == "folder" {
		path, err = utils.BrowseForFolder("Select the No HD mod folder")
	} else {
		path, err = utils.BrowseForFile("Select the No HD mod archive or modinfo.json",
			[]utils.FileDialogFilter{{Name: "No HD mod (*.zip;*.json)", Pattern: "*.zip;*.json"}, {Name: "All files", Pattern: "*.*"}}, "", "zip")
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "cancelled": path == ""})
}

func (s *HttpServer) nohdToggleAPI(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeNoHD(w, r)
	if !ok {
		return
	}
	if err := nohd.Toggle(req.Character, req.Enabled); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"character": req.Character, "enabled": req.Enabled})
}

// hasNoHDMod reports whether the launch arguments run the No HD mod.
func hasNoHDMod(args string) bool { return nohd.HasModArg(args) }
