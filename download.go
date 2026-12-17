package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed assets.json
var manifest []byte

type asset struct {
	Name, URL, SHA256 string
	Size              int64
}

func assets() []asset {
	var a []asset
	if err := json.Unmarshal(manifest, &a); err != nil || len(a) == 0 {
		panic("missing manifest")
	}
	return a
}
func (a asset) image() bool { return strings.HasPrefix(a.Name, "desktop.tar.xz.") }
func verified(path string, a asset) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || s.Size() != a.Size {
		return false
	}
	digest := sha256.New()
	_, e = io.Copy(digest, f)
	return e == nil && hex.EncodeToString(digest.Sum(nil)) == a.SHA256
}

type progress struct {
	Label             string
	Done, Total, Rate int64
}
type transfers struct {
	client      *http.Client
	log         logFn
	update      func(progress)
	total, base int64
	timeout     time.Duration
}

func newTransfers(addr string, log logFn, report func(progress)) (*transfers, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DisableCompression = true
	tr.ResponseHeaderTimeout = 25 * time.Second
	tr.DialContext = (&net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	if addr != "" {
		host, p, e := net.SplitHostPort(addr)
		if e != nil {
			host, p = "127.0.0.1", addr
		}
		ip := net.ParseIP(host)
		if _, ok := validPort(p); !ok || ip == nil || !(ip.IsLoopback() || ip.IsPrivate()) {
			return nil, errors.New("下载代理仅支持本机 HTTP 端口或内网 IP:端口")
		}
		proxyURL := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, p)}
		tr.Proxy = http.ProxyURL(proxyURL)
	}
	c := &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("无效跳转")
		}
		return nil
	}}
	if report == nil {
		report = func(progress) {}
	}
	return &transfers{client: c, log: log, update: report, timeout: 40 * time.Second}, nil
}
func (t *transfers) request(ctx context.Context, a asset, start int64, probe bool) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
	if e != nil {
		return nil, e
	}
	if probe {
		req.Header.Set("Range", "bytes=0-0")
	} else if start > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
	}
	resp, e := t.client.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s HTTP %d", req.URL.Hostname(), resp.StatusCode)
	}
	return resp, nil
}
func (t *transfers) probe(ctx context.Context, a asset) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, e := t.request(ctx, a, 0, true)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	_, e = io.ReadFull(resp.Body, make([]byte, 1))
	return e
}
func (t *transfers) fetch(ctx context.Context, a asset, dest string) error {
	part := dest + ".part"
	if verified(part, a) {
		return os.Rename(part, dest)
	}
	var last error
	for n := 0; n < 4; n++ {
		if n > 0 {
			t.log(fmt.Sprintf("传输中断 · %s · 第 %d/3 次重试 · %v", a.Name, n, last))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(1<<n) * time.Second):
			}
		}
		last = t.attempt(ctx, a, part)
		if last == nil {
			if verified(part, a) {
				return os.Rename(part, dest)
			}
			last = errors.New("SHA-256 不匹配")
			if e := os.Truncate(part, 0); e != nil {
				return e
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return fmt.Errorf("%s 下载失败，已保留进度。可修改下载代理后继续：%w", a.Name, last)
}
func (t *transfers) attempt(ctx context.Context, a asset, part string) error {
	f, e := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	offset, e := f.Seek(0, io.SeekEnd)
	if e != nil {
		return e
	}
	if offset >= a.Size {
		offset = 0
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, e := t.request(ctx, a, offset, false)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 206 {
		expected := fmt.Sprintf("bytes %d-%d/%d", offset, a.Size-1, a.Size)
		if resp.Header.Get("Content-Range") != expected {
			return errors.New("下载范围与清单不符")
		}
	} else {
		if offset > 0 {
			t.log("源站未提供续传，仅重新下载当前文件")
		}
		offset = 0
	}
	if resp.ContentLength >= 0 && resp.ContentLength != a.Size-offset {
		return errors.New("文件长度与清单不符")
	}
	if offset == 0 {
		if e = f.Truncate(0); e != nil {
			return e
		}
		if _, e = f.Seek(0, io.SeekStart); e != nil {
			return e
		}
	}
	timer := time.AfterFunc(t.timeout, cancel)
	defer timer.Stop()
	last := time.Now()
	previous := offset
	label := a.Name
	if a.image() {
		label = "桌面分片 " + strings.TrimPrefix(a.Name, "desktop.tar.xz.")
	}
	t.update(progress{label, t.base + offset, t.total, 0})
	r := resp.Body
	buf := make([]byte, 128*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			timer.Reset(t.timeout)
			if offset+int64(n) > a.Size {
				return errors.New("收到超出预期的数据")
			}
			if _, e = f.Write(buf[:n]); e != nil {
				return e
			}
			offset += int64(n)
		}
		if elapsed := time.Since(last); elapsed >= time.Second || offset == a.Size {
			rate := int64(float64(offset-previous) / elapsed.Seconds())
			t.update(progress{label, t.base + offset, t.total, rate})
			last = time.Now()
			previous = offset
		}
		if err != nil {
			if err == io.EOF && offset == a.Size {
				return f.Sync()
			}
			if ctx.Err() != nil {
				return errors.New("连接已取消或连续 40 秒无数据")
			}
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
}
func (t *transfers) obtain(ctx context.Context, dir string, list []asset, offline bool) error {
	if !offline {
		if e := os.MkdirAll(filepath.Join(dir, "full"), 0700); e != nil {
			return e
		}
	}
	var needed []asset
	t.total, t.base = 0, 0
	for _, a := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		t.total += a.Size
		if verified(payload(dir, a), a) {
			t.base += a.Size
		} else {
			needed = append(needed, a)
		}
	}
	if offline && len(needed) > 0 {
		var size int64
		for _, a := range needed {
			size += a.Size
		}
		hint := "请复制完整离线目录，或勾选“允许联网补齐”后再次启动"
		if !needed[0].image() {
			hint = "当前实例需要完整版。可勾选“允许联网补齐”后再次启动，或使用完整离线包。仅需基础版可改用新实例名并选择基础版"
		}
		return fmt.Errorf("离线文件缺失或损坏：%s 等共 %d 个（约 %.1f MB）。%s", needed[0].Name, len(needed), float64(size)/1e6, hint)
	}
	if len(needed) > 0 {
		t.log("校验缓存后需下载 " + strconv.FormatInt((t.total-t.base+999999)/1000000, 10) + " MB")
		if e := fetchSources(ctx, t, needed); e != nil {
			t.log("预检未通过，稍后自动重试一次")
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
			if e = fetchSources(ctx, t, needed); e != nil {
				return e
			}
		}
		for _, a := range needed {
			if err := t.fetch(ctx, a, payload(dir, a)); err != nil {
				return err
			}
			t.base += a.Size
		}
	}
	t.update(progress{"校验通过", t.total, t.total, 0})
	return nil
}
