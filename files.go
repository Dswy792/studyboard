package main

import (
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// files.go owns the read side of the Vault: the file index, the overview
// scan and raw content serving.
func registerFiles(mux *http.ServeMux, a *app) {
	index := func(w http.ResponseWriter, r *http.Request) {
		files, summary, err := scan(a.root, time.Now())
		if err != nil {
			http.Error(w, "无法读取文件目录", 500)
			return
		}
		if r.URL.Path == "/api/overview" {
			respond(w, summary)
			return
		}
		respond(w, map[string]any{"id": a.id, "files": files, "overview": summary})
	}
	mux.HandleFunc("GET /api/files", index)
	mux.HandleFunc("GET /api/overview", index)
	mux.HandleFunc("GET /api/files/content", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if !visible(p) {
			http.NotFound(w, r)
			return
		}
		f, err := a.root.Open(filepath.FromSlash(p))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Vault-Mtime", fmt.Sprint(info.ModTime().UnixNano()))
		typ := map[string]string{".md": "text/plain; charset=utf-8", ".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif"}[strings.ToLower(path.Ext(p))]
		if typ == "" {
			typ = "application/octet-stream"
			w.Header().Set("Content-Disposition", "attachment")
		}
		w.Header().Set("Content-Type", typ)
		http.ServeContent(w, r, path.Base(p), info.ModTime(), f)
	})
}
