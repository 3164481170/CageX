package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const modelsURL = "https://api.anthropic.com/v1/models"

func zoneMode(zone string) string {
	if zone == "" {
		return "UTC"
	}
	return zone
}

func validTimezone(zone string) bool {
	switch zoneMode(zone) {
	case "auto", "UTC", "Asia/Tokyo", "Asia/Singapore", "Asia/Shanghai", "America/Los_Angeles", "America/New_York", "Europe/London":
		return true
	}
	return false
}

var zoneName = regexp.MustCompile(`^(UTC|[A-Za-z]+(/[A-Za-z0-9_+-]+){1,2})$`)

func zoneMessage(zone, mode string) string {
	if zone == "fallback" {
		return "未能取得时区，本次使用 UTC。可停止后手动选择时区并保存"
	}
	if len(zone) > 80 || !zoneName.MatchString(zone) {
		return "未读取到桌面时区，请停止后用新版启动器重新启动"
	}
	if mode == "auto" {
		return "桌面时区 · " + zone + "（按出口自动设置）"
	}
	return "桌面时区 · " + zone
}

// Use only the saved relay. The temporary client has no TUN, published ports,
// workbench DNS, shared home or app credentials. Pass the node via stdin.
func relayConfig(raw []byte) []byte {
	var cfg struct{ Outbounds []object }
	if json.Unmarshal(raw, &cfg) != nil || len(cfg.Outbounds) != 1 {
		return nil
	}
	out := cfg.Outbounds[0]
	if out["tag"] != "relay" || (out["type"] != "socks" && out["type"] != "vless") || !bytes.Equal(bytes.TrimSpace(raw), gateway(out)) {
		return nil
	}
	b, _ := json.Marshal(object{
		"log":       object{"level": "error"},
		"dns":       object{"servers": []object{{"type": "local", "tag": "bootstrap"}}},
		"route":     object{"default_domain_resolver": "bootstrap", "final": "relay"},
		"outbounds": cfg.Outbounds,
	})
	return b
}

func authResponse(b []byte) bool {
	var data struct{ Error struct{ Type string } }
	return json.Unmarshal(b, &data) == nil && data.Error.Type == "authentication_error"
}

func probeRelay(ctx context.Context, dir, gw string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "gateway.json"))
	if err != nil {
		return "skip"
	}
	config := relayConfig(raw)
	if config == nil {
		return "skip"
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "-i", "--pull=never", "--add-host=host.docker.internal:host-gateway", "--entrypoint", "timeout", gw, "13", "sing-box", "--disable-color", "-c", "stdin", "tools", "fetch", "-o", "relay", modelsURL)
	cmd.Stdin = bytes.NewReader(config)
	stdout, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return "skip"
	}
	b, err := io.ReadAll(io.LimitReader(stdout, 65536))
	stdout.Close()
	if waitErr := cmd.Wait(); err != nil || waitErr != nil {
		return "failed"
	}
	if authResponse(b) {
		return "auth"
	}
	return "reply"
}

type composeFn func(...string) (string, error)
type checkResult struct {
	code  int
	label string
}

func desktopProbe(compose composeFn, url string, ipv4 bool) checkResult {
	args := []string{"exec", "-T", "--user", "cage", "workbench", "sh", "-c",
		`curl -q --noproxy '*' -s --connect-timeout 7 --max-time 11 -o /dev/null -w '%{http_code} ' "$@"; printf '%d' "$?"`, "probe"}
	if ipv4 {
		args = append(args, "-4")
	}
	raw, err := compose(append(args, url)...)
	parts := strings.Fields(raw)
	if err != nil || len(parts) != 2 {
		return checkResult{0, "无法执行检测"}
	}
	code, _ := strconv.Atoi(parts[0])
	if code >= 100 && code <= 599 {
		text := fmt.Sprintf("HTTPS 已响应 · HTTP %d", code)
		if code == 401 {
			text += "（未提供密钥，符合预期）"
		}
		if code == 403 {
			text += "（请求被拒绝）"
		}
		if code == 429 {
			text += "（请求受限）"
		}
		return checkResult{code, text}
	}
	reason := map[string]string{"6": "DNS 解析失败", "7": "TCP 连接失败", "28": "连接或响应超时", "35": "TLS 握手失败", "52": "服务器未返回内容", "56": "连接中断", "60": "证书校验失败"}[parts[1]]
	if reason == "" {
		reason = "未获得 HTTP 响应"
	}
	return checkResult{0, reason}
}

func conclusion(relay string, api, v4, control int) string {
	switch {
	case api == 401:
		return "桌面已连到 API 并收到鉴权提示。若网页仍报错，请用新窗口复测。未验证账号或实际调用权限"
	case api == 403 || api == 429:
		return "API 有响应，但请求受限。请查看服务端访问策略或稍后重试"
	case api != 0:
		return "桌面已收到 HTTP 响应。请结合状态码排查，不能据此确认账号可用"
	case v4 != 0:
		return "仅 IPv4 复测收到响应。建议再测一次，对比双栈选路与偶发超时"
	case relay == "auth":
		return "独立节点可达，桌面未收到响应。优先检查桌面 DNS、网关转发和 TLS"
	case control != 0:
		return "普通 HTTPS 可达，API 未响应。请排查目标域名解析和服务链路，稍后复测"
	default:
		return "桌面与对照测试均未确认 API 可达。请检查代理、Docker 网络和 DNS 后复测"
	}
}

func browserProbe(compose composeFn, log logFn) string {
	script, err := files.ReadFile("bundle/check-browser.py")
	if err == nil {
		output, e := compose("exec", "-T", "--user", "cage", "workbench", "timeout", "35", "python3", "-I", "-c", string(script))
		parts := strings.Fields(output)
		if e == nil && len(parts) == 2 && (parts[0] == "ok" || parts[0] == "failed") && zoneName.MatchString(parts[1]) && len(parts[1]) <= 80 {
			verdict := "未通过"
			if parts[0] == "ok" {
				verdict = "通过"
			}
			log("临时 Chromium 跨站探测 · " + verdict + " · 浏览器时区 " + parts[1])
			return parts[0]
		}
	}
	log("临时浏览器未完成检测，无法判断跨站访问")
	return "unavailable"
}

func diagnose(ctx context.Context, dir, gw string, compose composeFn, log logFn) string {
	log("使用原代理独立访问 API · 不发送账号或密钥")
	relay := probeRelay(ctx, dir, gw)
	log("独立节点 · " + map[string]string{"auth": "收到 API 鉴权提示，服务可达", "reply": "收到响应，未识别到标准鉴权提示", "failed": "未完成请求或临时网关启动失败", "skip": "不支持当前配置或未启动检测"}[relay])
	api := desktopProbe(compose, modelsURL, false)
	log("桌面 API · " + api.label)
	var v4, control checkResult
	if api.code == 0 {
		v4 = desktopProbe(compose, modelsURL, true)
		log("桌面 API（仅 IPv4）· " + v4.label)
		control = desktopProbe(compose, "https://example.com/", false)
		log("普通 HTTPS 对照 · " + control.label)
	}
	log("正在用独立浏览器配置复测图标和首页，最多约 30 秒")
	browser := browserProbe(compose, log)
	if api.code == 401 && browser == "failed" {
		return "模型接口已回应鉴权请求，但浏览器跨站探测失败。重点检查浏览器策略、请求超时和探测地址"
	}
	if api.code == 0 && browser == "ok" {
		return "浏览器跨站访问成功，但桌面模型接口请求失败。请结合上面的连接阶段排查"
	}
	return conclusion(relay, api.code, v4.code, control.code)
}
