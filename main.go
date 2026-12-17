package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

// Check sizes for a quick UI hint. Installation verifies each SHA-256.
func fullIncluded(dir string) bool {
	for _, a := range plan("full", false, true) {
		info, err := os.Stat(payload(dir, a))
		if err != nil || !info.Mode().IsRegular() || info.Size() != a.Size {
			return false
		}
	}
	return true
}

func panel(root, host, key string) http.Handler {
	var lock sync.Mutex
	html := page
	if exe, err := os.Executable(); err == nil {
		offline := filepath.Join(filepath.Dir(exe), "offline")
		if _, err = os.Stat(offline); err == nil {
			html = bytes.ReplaceAll(page, []byte(`data-local="online"`), []byte(`data-local="offline"`))
			if !fullIncluded(offline) {
				html = bytes.ReplaceAll(html, []byte(`<option value="base">`), []byte(`<option value="base" selected>`))
			}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != host {
			http.Error(w, "host", 403)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(html)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/manage" || r.Header.Get("Origin") != "http://"+host ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
			http.Error(w, "请重新打开启动器中的管理链接", 403)
			return
		}
		var req request
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
			http.Error(w, "无效输入", 400)
			return
		}
		if !lock.TryLock() {
			http.Error(w, "当前有其他部署任务", 409)
			return
		}
		defer lock.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), maxWait)
		defer cancel()
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		notify := func(line string) { enc.Encode(result{Message: line}); http.NewResponseController(w).Flush() }
		req.Report = func(stats progress) { enc.Encode(result{Progress: &stats}); http.NewResponseController(w).Flush() }
		res, err := execute(ctx, root, req, notify)
		if err != nil {
			notify("未完成 · " + err.Error())
			return
		}
		enc.Encode(res)
	})
}
func main() {
	root, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	root = filepath.Join(root, "CageX")
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		log.Fatal(e)
	}
	host := ln.Addr().String()
	key := token(32)
	link := "http://" + host + "/#" + key
	fmt.Printf("CageX %s  •  本机管理页（请勿分享）\n%s\n数据目录 %s\n关闭此窗口会退出管理页，已启动的桌面继续运行。\n", version, link, root)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	if os.Getenv("CAGEX_HEADLESS") == "" {
		go cmd.Run()
	}
	s := &http.Server{Handler: panel(root, host, key), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(s.Serve(ln))
}
