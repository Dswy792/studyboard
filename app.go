package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"strings"
)

// app is the shared kernel every feature file depends on. Feature files
// register their own routes and take the kernel as a single dependency.
type app struct {
	root *os.Root
	dir  string
	id   string
	cfg  config
}

type config struct {
	mode       string
	agentWrite bool
	autoOpen   bool
}

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

// visible only accepts slash paths inside the visible Vault.
func visible(p string) bool {
	if !fs.ValidPath(p) || strings.ContainsAny(p, "\\:") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
