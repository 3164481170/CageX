package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type object = map[string]any

var invalid = errors.New("请填写本机混合端口、内网 IP:端口，或 VLESS / REALITY / TCP 链接。检查 UUID、SNI、公钥和短 ID。")

func validPort(s string) (int, bool) {
	n, e := strconv.Atoi(s)
	return n, e == nil && n > 0 && n <= 65535 && strconv.Itoa(n) == s
}

func proxy(input string) (object, string, error) {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "vless://") {
		host, p := "host.docker.internal", input
		if strings.Contains(input, ":") {
			h, v, err := net.SplitHostPort(input)
			if err != nil || !net.ParseIP(h).IsPrivate() || net.ParseIP(h).To4() == nil {
				return nil, "", invalid
			}
			host, p = h, v
		}
		port, ok := validPort(p)
		if !ok {
			return nil, "", invalid
		}
		return object{"tag": "relay", "type": "socks", "server": host, "server_port": port, "version": "5"}, "http://" + net.JoinHostPort(host, p), nil
	}
	u, err := url.Parse(input)
	if err != nil || u.User == nil || u.Path != "" && u.Path != "/" {
		return nil, "", invalid
	}
	id := u.User.Username()
	_, hasPassword := u.User.Password()
	port, ok := validPort(u.Port())
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || hasPassword || !ok || !regexp.MustCompile("(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$").MatchString(id) {
		return nil, "", invalid
	}
	domain := regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$")
	host := u.Hostname()
	if !domain.MatchString(host) && net.ParseIP(host) == nil {
		return nil, "", invalid
	}
	key, err := base64.RawURLEncoding.DecodeString(q.Get("pbk"))
	flow, fp := q.Get("flow"), q.Get("fp")
	if err != nil || len(key) != 32 || !domain.MatchString(q.Get("sni")) ||
		!regexp.MustCompile("(?i)^([0-9a-f]{2}){0,8}$").MatchString(q.Get("sid")) ||
		q.Get("security") != "reality" || (flow != "" && flow != "xtls-rprx-vision") ||
		(q.Get("type") != "" && q.Get("type") != "tcp") || (q.Get("encryption") != "" && q.Get("encryption") != "none") {
		return nil, "", invalid
	}
	if fp == "" {
		fp = "chrome"
	}
	return object{"tag": "relay", "type": "vless", "server": host, "server_port": port, "uuid": id, "flow": flow,
		"tls": object{"enabled": true, "server_name": q.Get("sni"), "utls": object{"enabled": true, "fingerprint": fp},
			"reality": object{"enabled": true, "public_key": q.Get("pbk"), "short_id": q.Get("sid")}}}, "", nil
}

// Compose publishes the desktop on loopback. The upstream client owns its own route.
func gateway(out object) []byte {
	cfg := object{
		"log":       object{"level": "error"},
		"dns":       object{"servers": []object{{"tag": "bootstrap", "type": "local"}, {"tag": "resolver", "type": "https", "server": "1.1.1.1", "detour": "relay"}}, "final": "resolver"},
		"inbounds":  []object{{"type": "tun", "interface_name": "cx0", "address": []string{"10.242.1.1/30", "fd84:2cf2:11::1/126"}, "auto_route": true, "strict_route": true, "stack": "gvisor"}},
		"route":     object{"default_domain_resolver": "bootstrap", "auto_detect_interface": true, "rules": []object{{"port": 53, "action": "hijack-dns"}}, "final": "relay"},
		"outbounds": []object{out},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return b
}
