package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func example(url string) asset {
	return asset{Name: "desktop.tar.xz.000", URL: url, Size: 10, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("0123456789")))}
}

func TestInterruptedDownload(t *testing.T) {
	var last progress
	tr, _ := newTransfers("", func(string) {}, func(p progress) { last = p })
	tr.total = 10
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Range") {
		case "":
			w.Header().Set("Content-Length", "10")
			io.WriteString(w, "0123")
		case "bytes=4-":
			w.Header().Set("Content-Range", "bytes 4-9/10")
			w.WriteHeader(206)
			io.WriteString(w, "456789")
		default:
			t.Error("bad range")
		}
	}))
	defer s.Close()
	a := example(s.URL)
	path := filepath.Join(t.TempDir(), a.Name)
	if e := tr.fetch(context.Background(), a, path); e != nil || !verified(path, a) || last.Done != 10 {
		t.Fatal(e, last)
	}
}
func TestIgnoredRange(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "0123456789")
	}))
	defer s.Close()
	tr, _ := newTransfers("", func(string) {}, nil)
	a := example(s.URL)
	path := filepath.Join(t.TempDir(), a.Name)
	os.WriteFile(path+".part", []byte("123"), 0600)
	if err := tr.fetch(context.Background(), a, path); err != nil || !verified(path, a) {
		t.Fatal(err)
	}
}
func TestStall(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "0")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer s.Close()
	tr, _ := newTransfers("", func(string) {}, nil)
	tr.timeout = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "a.part")
	e := tr.attempt(ctx, example(s.URL), path)
	if b, _ := os.ReadFile(path); e == nil || string(b) != "0" || ctx.Err() != nil {
		t.Fatal(e)
	}
}
func TestOfflineCorrupt(t *testing.T) {
	tr, _ := newTransfers("", func(string) {}, nil)
	d := t.TempDir()
	a := example("https://example.invalid")
	os.WriteFile(payload(d, a), []byte("012345678x"), 0600)
	if e := tr.obtain(context.Background(), d, []asset{a}, true); e == nil || !strings.Contains(e.Error(), "损坏") {
		t.Fatal(e)
	}
	os.WriteFile(payload(d, a), []byte("0123456789"), 0600)
	if e := tr.obtain(context.Background(), d, []asset{a}, false); e != nil {
		t.Fatal(e)
	}
}
func TestManifest(t *testing.T) {
	if len(plan("base", true, true)) != 27 || len(plan("full", false, true)) != 3 {
		t.Fatal("manifest")
	}
	for _, addr := range []string{"http://unsafe/", "localhost:80", "8.8.8.8:80", "-1"} {
		if _, e := newTransfers(addr, nil, nil); e == nil {
			t.Error(addr)
		}
	}
}
func TestPublicFiles(t *testing.T) {
	d := os.Getenv("CX_MEDIA")
	if d == "" {
		t.Skip("set CX_MEDIA to check public sources and Docker import")
	}
	tr, _ := newTransfers("", func(s string) { t.Log(s) }, nil)
	if e := fetchSources(context.Background(), tr, assets()); e != nil {
		t.Fatal(e)
	}
	if e := tr.obtain(context.Background(), d, assets(), true); e != nil {
		t.Fatal(e)
	}
	if e := loadDesktop(context.Background(), d, tr.log); e != nil {
		t.Fatal(e)
	}
}

func TestReuseVerifiedOnly(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	a := example("https://example.invalid")
	b := a
	b.Name = "desktop.tar.xz.001"
	os.WriteFile(payload(src, a), []byte("0123456789"), 0600)
	os.WriteFile(payload(src, b), []byte("012345678X"), 0600)
	os.WriteFile(filepath.Join(src, "state.json"), []byte("private"), 0600)
	if e := reuseCache(context.Background(), src, dst, []asset{a, b}); e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir(dst)
	if e != nil || len(entries) != 1 || !verified(payload(dst, a), a) {
		t.Fatal(e, entries)
	}
}

func TestSavedFullInBaseBundle(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "main"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main", "state.json"), []byte(`{"Port":6091,"Password":"12345678","BuildProxy":"secret","Mode":"full"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r := request{Name: "main", Action: "profile"}
	got, e := execute(context.Background(), dir, r, func(string) {})
	if e != nil || got != (result{Mode: "full", Port: 6091}) {
		t.Fatal("profile must only return version and port", e)
	}
	r.Action = "start"
	r.Mode = "base"
	r.Port = 6091
	if _, e = execute(context.Background(), dir, r, func(string) {}); e == nil || !strings.Contains(e.Error(), "保存设置") {
		t.Fatal("silent mismatch", e)
	}
	tr, _ := newTransfers("", func(string) {}, nil)
	e = tr.obtain(context.Background(), dir, plan("full", false, true), true)
	if e == nil || !strings.Contains(e.Error(), "383.0 MB") || !strings.Contains(e.Error(), "允许联网补齐") {
		t.Fatal(e)
	}
	if fullIncluded(dir) {
		t.Fatal("missing components")
	}
}

func TestOfflineSupplement(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runtime.tar" {
			t.Errorf("requested cached file %s", r.URL.Path)
		}
		io.WriteString(w, "0123456789")
	}))
	defer s.Close()
	base := example(s.URL + "/desktop")
	extra := example(s.URL + "/runtime.tar")
	extra.Name = "runtime.tar"
	for path, value := range map[string]string{payload(src, base): "0123456789", payload(dst, base): "bad"} {
		if e := os.WriteFile(path, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	list := []asset{base, extra}
	ctx := context.Background()
	if e := reuseCache(ctx, src, dst, list); e != nil {
		t.Fatal(e)
	}
	tr, _ := newTransfers("", func(string) {}, nil)
	if e := tr.obtain(ctx, dst, list, false); e != nil {
		t.Fatal(e)
	}
	if !verified(payload(dst, base), base) || !verified(payload(dst, extra), extra) {
		t.Fatal("incomplete cache")
	}
	if _, err := os.Stat(payload(src, extra)); !os.IsNotExist(err) {
		t.Fatal("changed original offline package")
	}
}
