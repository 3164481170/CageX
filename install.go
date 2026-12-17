package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const localGateway = "cagex-gateway:1.14.9"

//go:embed LICENSE
var license []byte

//go:embed README.md
var readme []byte

func imageID(ctx context.Context, name string) string {
	out, e := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", name).Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func arch(ctx context.Context) string {
	out, _ := exec.CommandContext(ctx, "docker", "version", "--format", "{{.Server.Os}}/{{.Server.Arch}}").Output()
	return strings.TrimSpace(string(out))
}

func payload(dir string, a asset) string {
	if !a.image() {
		return filepath.Join(dir, "full", a.Name)
	}
	return filepath.Join(dir, a.Name)
}
func plan(mode string, base bool, full bool) []asset {
	var list []asset
	for _, a := range assets() {
		if a.image() && base || !a.image() && mode == "full" && full {
			list = append(list, a)
		}
	}
	return list
}

func gatewayAvailable(ctx context.Context) bool {
	// Docker Engine reports the config ID or the OCI manifest digest depending on the store.
	id := imageID(ctx, localGateway)
	return id == "sha256:5cd2dcc270e48558da9df72cdda53dbd40d61cbde677095e82b6aea7eb8b1571" || id == "sha256:bb7a99c5546a105f03a907723246b4fd1f9bfe5e919e0d47318110a48ff59a25"
}
func baseAvailable(ctx context.Context) bool {
	id := imageID(ctx, "cagex-workbench:"+imageVersion+"-base")
	return id == "sha256:e747d84e66c4ed25afbe8378f76add86105f140d99fbf9a95d3e3d2b62899f12" || id == "sha256:49b1b2c6084a03c849a9a4f5d047ea3af35abfa43ea5abca6ef00f8fdadf5f1c"
}

func loadDesktop(ctx context.Context, dir string, log logFn) error {
	var streams []io.Reader
	for _, a := range plan("base", true, false) {
		file, e := os.Open(payload(dir, a))
		if e != nil {
			return e
		}
		defer file.Close()
		streams = append(streams, file)
	}
	log("正在导入已校验的桌面与网关，解压期间不消耗网络流量")
	cmd := exec.CommandContext(ctx, "docker", "load", "--quiet")
	cmd.Stdin = io.MultiReader(streams...)
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		return errors.New("Docker 导入失败，请检查虚拟磁盘空间和 Docker 版本")
	}
	if !baseAvailable(ctx) || !gatewayAvailable(ctx) {
		return errors.New("导入后镜像 ID 不符，停止启动")
	}
	return nil
}

func installFull(ctx context.Context, dir string, log logFn) error {
	log("离线安装 Claude Desktop 与 Claude Code，等待本地镜像写入")
	d := filepath.Join(dir, "full")
	data, e := files.ReadFile("bundle/Fullfile")
	if e != nil {
		return e
	}
	if e = write(filepath.Join(d, "Dockerfile"), data); e != nil {
		return e
	}
	if e = write(filepath.Join(d, ".dockerignore"), []byte("*\n!desktop.deb\n!cli.tgz\n!runtime.tar\n")); e != nil {
		return e
	}
	cmd := exec.CommandContext(ctx, "docker", "build", "--network=none", "--pull=false", "--progress=plain", "-t", "cagex-workbench:"+imageVersion+"-full", ".")
	cmd.Dir = d
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		return errors.New("完整版本地安装失败，请检查 Docker 空间及终端日志。下载已缓存，可再次启动")
	}
	return nil
}

func offlineLauncher(dir, exe string) error {
	binary := "CageX"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	data, e := os.ReadFile(exe)
	if e != nil {
		return e
	}
	if e = write(filepath.Join(dir, binary), data); e != nil {
		return e
	}
	if e = os.Chmod(filepath.Join(dir, binary), 0755); e != nil {
		return e
	}
	if e = write(filepath.Join(dir, "LICENSE"), license); e != nil {
		return e
	}
	if e = write(filepath.Join(dir, "README.md"), readme); e != nil {
		return e
	}
	if runtime.GOOS == "darwin" {
		start := filepath.Join(dir, "Start.command")
		if e = write(start, []byte("#!/bin/sh\ncd \"$(dirname \"$0\")\" || exit 1\nexec ./CageX\n")); e != nil {
			return e
		}
		return os.Chmod(start, 0755)
	}
	return nil
}

func fetchSources(ctx context.Context, t *transfers, list []asset) error {
	seen := map[string]bool{}
	for _, a := range list {
		host := strings.Split(a.URL, "/")[2]
		if seen[host] {
			continue
		}
		seen[host] = true
		start := time.Now()
		if e := t.probe(ctx, a); e != nil {
			return fmt.Errorf("无法连接 %s，请检查下载代理或网络：%w", host, e)
		}
		t.log(fmt.Sprintf("%s 可连接 · %d ms", host, time.Since(start).Milliseconds()))
	}
	return nil
}

func prepare(ctx context.Context, root string, r request, p profile, log logFn, report func(progress)) (result, error) {
	var empty result
	exe, e := os.Executable()
	if e != nil {
		return empty, e
	}
	exeDir := filepath.Dir(exe)
	cache := filepath.Join(root, "cache", imageVersion+"-amd64")
	dir := cache
	offlineDir := filepath.Join(exeDir, "offline")
	_, offlineErr := os.Stat(offlineDir)
	if offlineErr != nil && !os.IsNotExist(offlineErr) {
		return empty, errors.New("无法读取离线目录，请检查访问权限")
	}
	offline := offlineErr == nil
	export := r.Action == "export"
	if offline {
		dir = offlineDir
	}
	if export {
		if offline {
			return empty, errors.New("当前已经在离线包中，请直接复制整个目录")
		}
		home, e := os.UserHomeDir()
		if e != nil {
			return empty, e
		}
		dir = filepath.Join(home, "CageX-Offline-"+version+"-"+p.Mode, "offline")
	}
	if offline && !r.Repair && r.Action != "probe" {
		r.Download = ""
	}
	t, e := newTransfers(r.Download, log, report)
	if e != nil {
		return empty, e
	}
	if r.Action == "probe" {
		if e = fetchSources(ctx, t, plan(p.Mode, true, true)); e != nil {
			return empty, e
		}
		return result{Message: "下载源预检通过。此项不测试桌面运行代理。"}, nil
	}
	full := p.Mode == "full" && (export || r.Action == "rebuild" || imageID(ctx, "cagex-workbench:"+imageVersion+"-full") == "")
	base := export || !gatewayAvailable(ctx) || (full || p.Mode == "base" || r.Action == "rebuild") && !baseAvailable(ctx)
	list := plan(p.Mode, base, full)
	if len(list) > 0 {
		if offline && r.Repair {
			log("校验本地离线包和下载缓存，只联网补齐缺失或损坏的文件")
			if e = reuseCache(ctx, offlineDir, cache, list); e != nil {
				return empty, fmt.Errorf("无法将离线文件复制到本机缓存，请检查空间和权限：%w", e)
			}
			dir = cache
			offline = false
		} else if offline {
			log("使用本地离线包 · 校验文件完整性")
		} else {
			log("检查已下载的文件，完整文件可复用")
		}
		if export {
			if e = reuseCache(ctx, cache, dir, list); e != nil {
				return empty, e
			}
		}
		if e = t.obtain(ctx, dir, list, offline); e != nil {
			return empty, e
		}
	}
	if export {
		target := filepath.Dir(dir)
		if e = offlineLauncher(target, exe); e != nil {
			return empty, e
		}
		return result{Message: "离线包已生成，复制整个目录到同系统同架构设备：" + target}, nil
	}
	if base {
		if e = loadDesktop(ctx, dir, log); e != nil {
			return empty, e
		}
	}
	if full {
		if e = installFull(ctx, dir, log); e != nil {
			return empty, e
		}
	}
	return empty, nil
}

// Copy only verified deployment files. Never include instance settings, credentials or user volumes.
func reuseCache(ctx context.Context, src, dst string, list []asset) error {
	for _, a := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		from, to := payload(src, a), payload(dst, a)
		if verified(to, a) || !verified(from, a) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
			return err
		}
		if err := copyAsset(from, to); err != nil {
			return err
		}
	}
	return nil
}
func copyAsset(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.CreateTemp(filepath.Dir(dst), ".copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, f)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(out.Name(), dst)
}
