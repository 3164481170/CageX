package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGatewayMigration(t *testing.T) {
	// Fingerprints of the synthetic configs produced by v0.2.3.
	for _, tc := range []struct{ input, hash string }{
		{"7890", ""},
		{"192.168.1.2:1080", "05e45b91275f3fe6a1f31ad72ba1092041a04771d3689e8a42d19613a3ac8784"},
		{sample, "ebe69b2b9f8ad60299872cb2f9c5237c84e9505de37968e0a918ddee3e443444"},
	} {
		out, _, err := proxy(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		old := encodeGateway(out, false)
		if tc.hash != "" && fmt.Sprintf("%x", sha256.Sum256(old)) != tc.hash {
			t.Fatal("legacy gateway fixture changed")
		}
		got, changed := migratedGateway(old)
		if !changed || !bytes.Equal(got, gateway(out)) {
			t.Fatal("migration failed to preserve proxy settings")
		}
		custom := bytes.Replace(old, []byte("error"), []byte("warn"), 1)
		for _, raw := range [][]byte{got, custom, []byte("{")} {
			if next, changed := migratedGateway(raw); changed || !bytes.Equal(next, raw) {
				t.Fatal("rewrote current, customized or malformed config")
			}
		}
	}
}

func TestDesktopDNS(t *testing.T) {
	dir := t.TempDir()
	if err := unpack(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "desktop-resolv.conf")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0644 {
		t.Fatal("desktop must be able to read the DNS settings")
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "nameserver 127.0.0.1\n") || bytes.Count(data, []byte("nameserver")) != 1 {
		t.Fatal("unexpected fallback resolver")
	}
	stack, err := os.ReadFile(filepath.Join(dir, "stack.yaml"))
	if err != nil || !bytes.Contains(stack, []byte("./desktop-resolv.conf:/etc/resolv.conf:ro")) {
		t.Fatal("missing DNS mount")
	}
	var cfg struct {
		Inbounds []object
		DNS      struct {
			Servers []object
			Final   string
		}
		Route struct{ Rules []object }
	}
	out, _, err := proxy(sample)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(gateway(out), &cfg); err != nil {
		t.Fatal(err)
	}
	var listener, resolver bool
	for _, in := range cfg.Inbounds {
		if in["tag"] == "desktop-dns" {
			listener = in["type"] == "direct" && in["listen"] == "127.0.0.1" && in["listen_port"] == float64(53) && in["network"] == nil
		}
	}
	for _, s := range cfg.DNS.Servers {
		if s["tag"] == cfg.DNS.Final {
			resolver = s["type"] == "https" && s["detour"] == "relay"
		}
	}
	if !listener || !resolver || len(cfg.Route.Rules) == 0 || cfg.Route.Rules[0]["inbound"] != "desktop-dns" || cfg.Route.Rules[0]["action"] != "hijack-dns" {
		t.Fatal("expected local DNS listener routed to HTTPS via relay")
	}
}
