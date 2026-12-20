package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed all:vault-template
var starter embed.FS

// Only create a new directory. Never merge starter files into an existing Vault.
func initialize(name string) error {
	if err := os.Mkdir(name, 0755); err != nil {
		return fmt.Errorf("请选择一个尚不存在的目录: %w", err)
	}
	content, err := fs.Sub(starter, "vault-template")
	if err != nil {
		return err
	}
	err = fs.WalkDir(content, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file == "." {
			return nil
		}
		dest := filepath.Join(name, filepath.FromSlash(file))
		if d.IsDir() {
			return os.Mkdir(dest, 0755)
		}
		data, e := fs.ReadFile(content, file)
		if e != nil {
			return e
		}
		return os.WriteFile(dest, data, 0644)
	})
	if err != nil {
		return err
	}
	for _, folder := range []string{"Inbox", "规划/Daily", "DDL"} {
		if err := os.MkdirAll(filepath.Join(name, folder), 0755); err != nil {
			return err
		}
	}
	return nil
}
