package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// upload.go owns the write-once inbox path: strict filename policy,
// 64 MiB cap and collision-safe numbering.
func registerUpload(mux *http.ServeMux, a *app) {
	mux.HandleFunc("POST /api/files/upload", func(w http.ResponseWriter, r *http.Request) {
		upload(a.root, w, r)
	})
}

func upload(root *os.Root, w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "请选择文件", 400)
		return
	}
	part, err := mr.NextPart()
	if err != nil {
		http.Error(w, "缺少附件", 400)
		return
	}
	name := part.FileName()
	if !visible(name) || strings.ContainsAny(name, "/<>|?*\"") || part.FormName() != "file" {
		http.Error(w, "文件名无效", 400)
		return
	}
	dir := "Inbox/" + time.Now().Format("2006-01-02")
	if err = root.MkdirAll(dir, 0755); err != nil {
		http.Error(w, "无法创建 Inbox", 500)
		return
	}
	ext := path.Ext(name)
	for i := 0; i < 1000; i++ {
		dest := dir + "/" + name
		if i > 0 {
			dest = fmt.Sprintf("%s/%s (%d)%s", dir, strings.TrimSuffix(name, ext), i, ext)
		}
		f, e := root.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			break
		}
		n, e := io.Copy(f, part)
		closeErr := f.Close()
		if e != nil || closeErr != nil {
			root.Remove(dest)
			http.Error(w, "写入失败，请检查磁盘及文件大小（请求上限 64 MiB）", 400)
			return
		}
		respond(w, map[string]any{"path": dest, "size": n})
		return
	}
	http.Error(w, "无法保存文件", 500)
}
