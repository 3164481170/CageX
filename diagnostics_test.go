package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagnosticRelay(t *testing.T) {
	for _, s := range []string{"7890", sample} {
		out, _, err := proxy(s)
		if err != nil {
			t.Fatal(err)
		}
		raw := gateway(out)
		var cfg struct{ Inbounds, Outbounds []object }
		if json.Unmarshal(relayConfig(raw), &cfg) != nil || len(cfg.Inbounds) != 0 || len(cfg.Outbounds) != 1 || !bytes.Equal(gateway(cfg.Outbounds[0]), raw) {
			t.Fatal("relay mismatch")
		}
		if relayConfig(bytes.Replace(raw, []byte("error"), []byte("warn"), 1)) != nil {
			t.Fatal("custom config must not be used")
		}
	}
	if !authResponse([]byte(`{"error":{"type":"authentication_error"}}`)) || authResponse([]byte("denied")) {
		t.Fatal("ambiguous API result")
	}
}

func TestNetworkErrors(t *testing.T) {
	for raw, want := range map[string]string{"000 6": "DNS", "000 35": "TLS", "000 28": "超时", "401 0": "未提供密钥", "403 0": "被拒绝", "000 60": "证书"} {
		r := desktopProbe(func(args ...string) (string, error) {
			if args[len(args)-1] != modelsURL || args[len(args)-2] != "-4" {
				t.Fatal("unexpected request")
			}
			return raw, nil
		}, modelsURL, true)
		if !strings.Contains(r.label, want) {
			t.Fatal(r.label)
		}
	}
	for _, tc := range []struct{ api, browser, want string }{
		{"401 0", "failed Asia/Tokyo", "跨站探测失败"},
		{"401 0", "ok Asia/Tokyo", "收到鉴权提示"},
		{"000 6", "ok UTC", "接口请求失败"},
	} {
		got := diagnose(context.Background(), t.TempDir(), "", func(args ...string) (string, error) {
			if strings.Contains(args[len(args)-1], "chromium") {
				return tc.browser, nil
			}
			return tc.api, nil
		}, func(string) {})
		if !strings.Contains(got, tc.want) {
			t.Fatal(got)
		}
	}
	if !strings.Contains(conclusion("auth", 0, 0, 200), "桌面") || !strings.Contains(conclusion("auth", 0, 401, 200), "IPv4") {
		t.Fatal("incorrect branch")
	}
}

func TestZoneSettings(t *testing.T) {
	if zoneMode("") != "UTC" || validTimezone("../../etc") || validTimezone("bad\nzone") || !validTimezone("auto") || !validTimezone("Asia/Tokyo") {
		t.Fatal("invalid zone policy")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "main"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main", "state.json"), []byte(`{"Mode":"full","Port":6080,"Password":"12345678","Timezone":"auto"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := execute(context.Background(), dir, request{Action: "profile", Name: "main"}, func(string) {})
	if err != nil || got.Timezone != "auto" || got.Password != "" {
		t.Fatal("profile")
	}
}

func TestAutoZone(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("requires python3")
	}
	cmd := exec.Command("python3", "-I", "-c", `
from unittest.mock import patch
from zoneinfo import ZoneInfoNotFoundError
import runpy
resolve = runpy.run_path("bundle/desktop/timezone.py")["resolve"]
with patch("subprocess.check_output",return_value=b"Asia/Tokyo\n") as fetch:
    assert resolve("UTC")=="UTC" and not fetch.called
    assert resolve("auto")=="Asia/Tokyo"
    assert fetch.call_args.args[0][-1]=="https://ipinfo.io/timezone"
    for value in [b"../../tmp/config",b"<html>",b"Fake/Place",b"UTC\nBAD=1"]:
        fetch.return_value=value
        try: resolve("auto")
        except (ValueError,ZoneInfoNotFoundError): pass
        else: raise AssertionError(value)
`)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%s %v", b, e)
	}
}
