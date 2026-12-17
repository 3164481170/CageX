package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const sample = "vless://12345678-1234-1234-1234-123456789abc@192.0.2.1:443?security=reality&sni=example.org&flow=xtls-rprx-vision&pbk=0repltKa-fbbJDdER3-AZreLMg0IYkunqK_V1owFCjw&sid=01234567&type=tcp&fp=chrome#test"

func TestOutbound(t *testing.T) {
	for _, s := range []string{"7890", "192.168.1.2:1080", sample} {
		out, b, e := proxy(s)
		if e != nil {
			t.Fatal(e)
		}
		if (b == "") != (s == sample) {
			t.Fatal("build proxy mismatch")
		}
		data := gateway(out)
		if !json.Valid(data) || strings.Contains(string(data), "#test") {
			t.Fatal("gateway")
		}
		if dir := os.Getenv("CX_FIXTURES"); dir != "" {
			if e = os.WriteFile(dir+"/"+out["type"].(string)+".json", data, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
func TestInvalid(t *testing.T) {
	for _, v := range []string{"", "0", "-1", "65536", "abc", "1\nCX_MODE=bad", "bad.example:3128", "vless://bad", strings.Replace(sample, "tcp", "ws", 1), strings.Replace(sample, "sid=0", "sid=x", 1)} {
		if _, _, e := proxy(v); e == nil || strings.Contains(e.Error(), "12345678-") {
			t.Fatal("invalid input accepted or leaked")
		}
	}
}
func TestLocalOnly(t *testing.T) {
	h := panel(t.TempDir(), "localhost", "test")
	for _, v := range []struct{ host, key, origin string }{{"localhost", "", "http://localhost"}, {"localhost", "test", "https://example.org"}, {"attacker", "test", "http://localhost"}} {
		r := httptest.NewRequest("POST", "http://"+v.host+"/manage", nil)
		r.Header.Set("Authorization", "Bearer "+v.key)
		r.Header.Set("Origin", v.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
func TestProfiles(t *testing.T) {
	dir := t.TempDir()
	_, err := execute(context.Background(), dir, request{Name: "../bad"}, func(string) {})
	if err == nil {
		t.Fatal("unsafe name")
	}
	if e := unpack(dir); e != nil {
		t.Fatal(e)
	}
	d, e := os.ReadFile(dir + "/stack.yaml")
	if e != nil || !strings.Contains(string(d), gatewayImage) || !strings.Contains(string(d), "127.0.0.1:") {
		t.Fatal("manifest")
	}
}

func TestDocker(t *testing.T) {
	if os.Getenv("CX_DOCKER") != "1" {
		t.Skip("opt in with CX_DOCKER=1")
	}
	root := t.TempDir()
	req := request{Name: "test-" + strings.ToLower(strings.ReplaceAll(token(6), "_", "x")), Port: 39842, Action: "start", Mode: "base", Proxy: "17890", Timezone: "Asia/Tokyo"}
	call := func(action string) (result, error) {
		req.Action = action
		return execute(context.Background(), root, req, func(s string) { t.Log(s) })
	}
	defer func() {
		if _, e := call("stop"); e != nil {
			t.Error(e)
		}
	}()
	first, err := call("start")
	if err != nil {
		t.Fatal(err)
	}
	// noVNC responds before the X desktop is necessarily usable.
	id, err := exec.Command("docker", "ps", "-q", "--filter", "label=com.docker.compose.project=cagex-"+req.Name, "--filter", "label=com.docker.compose.service=workbench").Output()
	if err != nil || strings.TrimSpace(string(id)) == "" {
		t.Fatal("workbench not running", err)
	}
	cmd := exec.Command("docker", "exec", strings.TrimSpace(string(id)), "bash", "-ec", `
    export XAUTHORITY=$(ls -t /tmp/*/Xauthority |head -1)
    for n in {1..20}; do
      if xwininfo -root -tree | grep -q '"CageX Desktop"'; then exit 0; fi
      sleep .5
    done
    exit 1`)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("desktop shortcuts did not start: %s %v", out, e)
	}
	// Require an actual JS-rendered result, not just a browser process.
	cmd = exec.Command("docker", "exec", strings.TrimSpace(string(id)), "bash", "-ec", `
    test "$(cat /tmp/cagex-zone)" = Asia/Tokyo
    export TZ=$(tr '\0' '\n' <"/proc/$(for c in /proc/[0-9]*/comm; do if [[ $(cat "$c") == openbox ]]; then basename "$(dirname "$c")"; break; fi; done)/environ" | sed -n 's/^TZ=//p')
    test "$TZ" = Asia/Tokyo
    grep -Eq '^NoNewPrivs:[[:space:]]+1$' /proc/self/status
    grep -Eq '^Seccomp:[[:space:]]+2$' /proc/self/status
    unshare -U true
    if unshare -m true 2>/dev/null; then exit 1; fi
    timeout 25 chromium --headless --disable-background-networking --no-first-run --user-data-dir="$(mktemp -d)" --dump-dom 'data:text/html,%3Cscript%3Edocument.title%3DIntl.DateTimeFormat().resolvedOptions().timeZone%3C/script%3E' 2>/tmp/browser-check.log | grep -Fq '<title>Asia/Tokyo</title>'`)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("Chromium sandbox smoke test: %s %v", out, e)
	}
	req.Proxy = ""
	if os.Getenv("CX_DIAGNOSTICS") == "1" {
		result, e := call("network")
		if e != nil || result.Message == "" {
			t.Fatal("diagnostic failed", e)
		}
		t.Log(result.Message)
	}
	s, err := call("status")
	if err != nil || first.Password != s.Password || first.URL != s.URL {
		t.Fatal(s.Message, err)
	}
	resp, err := http.Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
}

func TestDesktopBundle(t *testing.T) {
	dir := t.TempDir()
	if err := unpack(dir); err != nil {
		t.Fatal(err)
	}
	raw, e := os.ReadFile(dir + "/stack.yaml")
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{"session", "desk.py", "horizon.svg", "timezone.py"} {
		data, err := os.ReadFile(dir + "/desktop/" + f)
		if err != nil || len(data) == 0 || !strings.Contains(string(raw), base64.StdEncoding.EncodeToString(data)) {
			t.Fatalf("desktop entrypoint missing %s", f)
		}
	}
	if len(raw) > 100000 {
		t.Fatal("entrypoint approaching Linux argument limit")
	}
}
