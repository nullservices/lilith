package server

import "net/http"

// itemFilterEditorPage serves the structured item-filter menu: a
// per-character category drill-down (uniques/sets/rares/magic/runes/gems/bases)
// that compiles and applies the filter through /api/itemfilter. Self-contained
// so it needs no embedded template. The page markup is itemFilterEditorHTMLv2.
func (s *HttpServer) itemFilterEditorPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(itemFilterEditorHTMLv2))
}
