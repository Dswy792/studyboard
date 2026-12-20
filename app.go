package main

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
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

func readRaw(root *os.Root, file string, limit int64) ([]byte, error) {
	f, err := root.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("文件超过 4 MiB 上限")
	}
	return data, err
}

// writeNote replaces a note's bytes atomically (hidden temp file + rename
// inside the same directory) and reports the new modification time.
func writeNote(root *os.Root, file, text string) (int64, error) {
	slash := filepath.FromSlash(file)
	tmp := filepath.Join(filepath.Dir(slash), "."+filepath.Base(slash)+".tmp")
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return 0, errors.New("无法写入文件")
	}
	_, werr := f.WriteString(text)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		root.Remove(tmp)
		return 0, errors.New("写入失败，请检查磁盘")
	}
	if err := root.Rename(tmp, slash); err != nil {
		root.Remove(tmp)
		return 0, errors.New("无法替换文件")
	}
	if info, e := root.Stat(slash); e == nil {
		return info.ModTime().UnixNano(), nil
	}
	return 0, nil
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
