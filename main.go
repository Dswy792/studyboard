package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed all:web/dist
var assets embed.FS

func main() {
	dir := flag.String("vault", "", "Path to an existing Vault")
	port := flag.Int("port", 7645, "Listening port")
	mode := flag.String("agent", "herdr", "Agent runner: herdr, codex or off")
	initVault := flag.Bool("init", false, "Create a new starter Vault before opening it")
	host := flag.String("listen", "127.0.0.1", "Loopback or a specific private IPv4 address")
	cert := flag.String("cert", "", "HTTPS certificate PEM")
	key := flag.String("key", "", "HTTPS private key PEM")
	autoOpen := flag.Bool("open", true, "Open the Windows browser when launching without -vault")
	flag.Parse()
	interactive := *dir == ""
	if flag.NArg() > 1 || (!interactive && flag.NArg() > 0) {
		log.Fatal("Specify one Vault directory")
	}
	if flag.NArg() == 1 {
		*dir = flag.Arg(0)
	}
	if *dir == "" {
		bin, e := os.Executable()
		if e != nil {
			log.Fatal(e)
		}
		*dir = filepath.Join(filepath.Dir(bin), "StudyVault")
		if _, e = os.Stat(*dir); os.IsNotExist(e) {
			*initVault = true
		}
	}
	ip := net.ParseIP(*host)
	secure := *cert != "" && *key != ""
	if ip == nil || ip.To4() == nil || !(ip.IsLoopback() || ip.IsPrivate()) || (!secure && (!ip.IsLoopback() || *cert != "" || *key != "")) {
		log.Fatal("Use 127.0.0.1 or specify a private IPv4 address with -cert and -key")
	}
	if *port < 0 || *port > 65535 {
		log.Fatal("Invalid port")
	}
	if secure {
		for _, path := range []string{*cert, *key} {
			target, e := filepath.Abs(path)
			if e != nil {
				log.Fatal(e)
			}
			vault, e := filepath.Abs(*dir)
			if e != nil {
				log.Fatal(e)
			}
			if rel, e := filepath.Rel(vault, target); e == nil && filepath.IsLocal(rel) {
				log.Fatal("Keep TLS files outside the Vault")
			}
		}
	}
	if *initVault {
		if err := initialize(*dir); err != nil {
			log.Fatal(err)
		}
	}
	root, err := os.OpenRoot(*dir)
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close()
	web, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		log.Fatal(err)
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(abs)))[:16]
	mux := http.NewServeMux()
	if err := registerAgent(mux, *mode, abs, root); err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(web))
	index := func(w http.ResponseWriter, r *http.Request) {
		files, summary, err := scan(root, time.Now())
		if err != nil {
			http.Error(w, "无法读取文件目录", 500)
			return
		}
		if r.URL.Path == "/api/overview" {
			respond(w, summary)
			return
		}
		respond(w, map[string]any{"id": id, "files": files, "overview": summary})
	}
	mux.HandleFunc("GET /api/files", index)
	mux.HandleFunc("GET /api/overview", index)
	mux.HandleFunc("GET /api/files/content", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if !visible(p) {
			http.NotFound(w, r)
			return
		}
		f, err := root.Open(filepath.FromSlash(p))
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
	mux.HandleFunc("POST /api/files/upload", func(w http.ResponseWriter, r *http.Request) {
		upload(root, w, r)
	})
	registerNotes(mux, root)
	ln, e := net.Listen("tcp4", fmt.Sprintf("%s:%d", ip.String(), *port))
	if e != nil && interactive && !secure {
		ln, e = net.Listen("tcp4", ip.String()+":0")
	}
	if e != nil {
		log.Fatal(e)
	}
	addr := ln.Addr().String()
	scheme := "http"
	secret := ""
	if secure {
		scheme = "https"
		secret = rand.Text()
	}
	localName := fmt.Sprintf("localhost:%d", ln.Addr().(*net.TCPAddr).Port)
	protect := http.NewCrossOriginProtection().Handler(mux)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr && !(ip.IsLoopback() && r.Host == localName) {
			http.Error(w, "Invalid host", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; font-src 'self' data:; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		if secure {
			user, pass, ok := r.BasicAuth()
			if !ok || user != "study" || subtle.ConstantTimeCompare([]byte(pass), []byte(secret)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="StudyBoard"`)
				http.Error(w, "Sign in to StudyBoard", 401)
				return
			}
		}
		protect.ServeHTTP(w, r)
	})
	url := scheme + "://" + addr
	log.Printf("StudyBoard %s", url)
	log.Printf("Vault %s", abs)
	if secure {
		fmt.Printf("HTTPS login   study   %s\n", secret)
	}
	if runtime.GOOS == "windows" && interactive && *autoOpen && !secure {
		exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe")
		if err := exec.Command(exe, "url.dll,FileProtocolHandler", url).Start(); err != nil {
			log.Print(err)
		}
	}
	s := http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	if secure {
		log.Fatal(s.ServeTLS(ln, *cert, *key))
	}
	log.Fatal(s.Serve(ln))
}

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

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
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
