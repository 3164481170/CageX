package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

//go:embed bundle
var files embed.FS

const version = "0.2.0"

type profile struct {
	Port                       int
	Password, BuildProxy, Mode string
}
type request struct {
	Action, Name, Proxy, Mode, Download string
	Report                              func(progress) `json:"-"`
	Port                                int
}
type result struct {
	Message       string
	URL, Password string
	Progress      *progress `json:",omitempty"`
}
type logFn func(string)

var validName = regexp.MustCompile("^[a-z][a-z0-9-]{0,23}$")

func token(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func write(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".next-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func unpack(dir string) error {
	return fs.WalkDir(files, "bundle", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		target := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "bundle")))
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		data, e := files.ReadFile(p)
		if e != nil {
			return e
		}
		return write(target, data)
	})
}
func execute(ctx context.Context, root string, r request, log logFn) (result, error) {
	var res result
	if r.Action == "probe" || r.Action == "export" {
		if r.Mode != "base" && r.Mode != "full" {
			return res, errors.New("请选择版本")
		}
		if r.Action == "export" && runtime.GOARCH != "amd64" {
			return res, errors.New("离线镜像包目前仅提供 x64 版")
		}
		return prepare(ctx, root, r, profile{Mode: r.Mode}, log, r.Report)
	}
	if !validName.MatchString(r.Name) {
		return res, errors.New("实例名须以小写字母开头，限 24 个小写字母、数字或连字符")
	}
	dir := filepath.Join(root, r.Name)
	file := filepath.Join(dir, "state.json")
	var p profile
	raw, err := os.ReadFile(file)
	fresh := os.IsNotExist(err)
	if !fresh && (err != nil || json.Unmarshal(raw, &p) != nil || len(p.Password) != 8) {
		return res, errors.New("无法读取实例配置，请检查本地文件")
	}
	if fresh {
		if r.Action != "start" {
			return res, errors.New("尚未创建这个实例")
		}
		p = profile{Port: r.Port, Password: token(6), Mode: r.Mode}
	}
	if r.Action == "save" {
		p.Port = r.Port
		p.Mode = r.Mode
	}
	if p.Port < 1024 || p.Port > 65535 || (p.Mode != "full" && p.Mode != "base") {
		return res, errors.New("桌面端口须在 1024–65535，版本请选择 full 或 base")
	}
	if r.Action != "start" && r.Action != "stop" && r.Action != "status" && r.Action != "rebuild" && r.Action != "save" {
		return res, errors.New("未知操作")
	}
	var candidate []byte
	if (r.Action == "start" || r.Action == "save") && (fresh || strings.TrimSpace(r.Proxy) != "") {
		out, b, e := proxy(r.Proxy)
		if e != nil {
			return res, e
		}
		candidate = gateway(out)
		p.BuildProxy = b
	}
	if !fresh && (r.Action == "start" || r.Action == "rebuild") {
		log(fmt.Sprintf("沿用实例 %s · %s · 端口 %d", r.Name, p.Mode, p.Port))
	}
	log("检查 Docker 与 Compose")
	if e := exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}").Run(); e != nil {
		return res, errors.New("请先安装并启动 Docker Desktop 或 Docker Engine")
	}
	if err = unpack(dir); err != nil {
		return res, err
	}
	platform := arch(ctx)
	if platform != "linux/amd64" && platform != "linux/arm64" {
		return res, errors.New("请切换至 Linux 容器，并检查 Docker 服务")
	}
	fast := platform == "linux/amd64"
	gw := gatewayImage
	if fast {
		gw = localGateway
	}
	env := append(os.Environ(), "CX_GATEWAY="+gw, fmt.Sprintf("CX_PORT=%d", p.Port), "CX_MODE="+p.Mode, "CX_TAG="+version+"-"+p.Mode, "CX_PASSWORD="+p.Password, "CX_BUILD_PROXY="+p.BuildProxy, "COMPOSE_DISABLE_ENV_FILE=1")
	compose := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-p", "cagex-" + r.Name, "-f", "stack.yaml"}, args...)...)
		cmd.Env = env
		cmd.Dir = dir
		var output bytes.Buffer
		cmd.Stdout = &output
		if args[0] == "build" {
			cmd.Stdout = os.Stderr
		}
		cmd.Stderr = os.Stderr
		e := cmd.Run()
		if e != nil {
			return "", fmt.Errorf("Compose %s 失败，请查看启动器终端。确认 Docker 使用 Linux 容器、Compose v2.24+ 且端口空闲", args[0])
		}
		return output.String(), nil
	}
	if r.Action == "save" {
		ids, e := compose("ps", "-aq")
		if e != nil {
			return res, e
		}
		if strings.TrimSpace(ids) != "" {
			return res, errors.New("请先通过管理页停止实例，再修改配置")
		}
	}
	if r.Action == "stop" {
		_, e := compose("down", "--timeout", "15")
		return result{Message: "已停止并保留个人卷"}, e
	}
	if r.Action == "status" {
		status, e := compose("ps", "--format", "{{.Service}}  {{.State}}  {{.Health}}")
		if e != nil {
			return res, e
		}
		res.Message = strings.TrimSpace(status)
		if res.Message == "" {
			res.Message = "已停止"
		}
		if strings.Count(status, "running  healthy") < 2 {
			return res, nil
		}
	} else {
		if candidate != nil {
			log("解析本机网络设置")
			path := filepath.Join(dir, "gateway.json")
			old, _ := os.ReadFile(path)
			if !fresh && r.Action != "save" && !bytes.Equal(old, candidate) {
				return res, errors.New("已有实例不允许意外覆盖代理。请停止后保存配置，或留空沿用原配置")
			}
			if fresh || r.Action == "save" {
				if e := write(path, candidate); e != nil {
					return res, e
				}
				b, _ := json.Marshal(p)
				if e := write(file, b); e != nil {
					if len(old) > 0 {
						e = errors.Join(e, write(path, old))
					}
					return res, e
				}
			}
		}
		if _, e := os.Stat(filepath.Join(dir, "gateway.json")); e != nil {
			return res, errors.New("缺少网关配置文件")
		}
		if _, e := compose("config", "--quiet"); e != nil {
			return res, e
		}
		if r.Action == "save" {
			if candidate == nil {
				b, _ := json.Marshal(p)
				if e := write(file, b); e != nil {
					return res, e
				}
			}
			return result{Message: "配置已保存，点击启动生效。个人卷未变更。"}, nil
		}
		if fast {
			if _, e := prepare(ctx, root, r, p, log, r.Report); e != nil {
				return res, e
			}
		} else {
			log("ARM64 使用 Docker 本地构建，下载缓存由 BuildKit 管理，进度见终端")
			if r.Action == "rebuild" || imageID(ctx, "cagex-workbench:"+version+"-"+p.Mode) == "" {
				if _, e := compose("build", "workbench"); e != nil {
					return res, e
				}
			}
			if imageID(ctx, gatewayImage) == "" {
				if _, e := compose("pull", "gateway"); e != nil {
					return res, e
				}
			}
		}
		log("验证网关配置")
		cfg, e := os.ReadFile(filepath.Join(dir, "gateway.json"))
		if e != nil {
			return res, e
		}
		in := exec.CommandContext(ctx, "docker", "run", "--pull=never", "--rm", "-i", "--network", "none", gw, "check", "-c", "stdin")
		in.Stdin = bytes.NewReader(cfg)
		if e := in.Run(); e != nil {
			return res, errors.New("网关配置或镜像验证失败。请停止后检查代理参数并保存设置")
		}
		log("启动网络与桌面，等待健康检查")
		if _, e := compose("up", "-d", "--wait", "--wait-timeout", "150", "--pull", "never"); e != nil {
			return res, e
		}
		res.Message = "桌面已就绪"
	}
	res.URL = fmt.Sprintf("http://127.0.0.1:%d/vnc.html?autoconnect=1&resize=remote", p.Port)
	res.Password = p.Password
	return res, nil
}

const gatewayImage = "ghcr.io/sagernet/sing-box@sha256:50b11435f399d25940b5e78abd313a0b6b5a53a7e2ad0394180c8bdef1fa742f"
const maxWait = 6 * time.Hour
