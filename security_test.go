package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Detect upstream drift and any broader allowance than the four Chromium calls.
func TestDesktopPolicy(t *testing.T) {
	upstream, err := files.ReadFile("bundle/security/moby-default.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(upstream)) != "3320527d4568265ac97a077609b1bfd4cfd0d789eeb9239b7e094b1526675406" {
		t.Fatal("review Moby baseline before updating its digest")
	}
	dir := t.TempDir()
	if err := unpack(dir); err != nil {
		t.Fatal(err)
	}
	generated, err := os.ReadFile(filepath.Join(dir, "security", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var old, newPolicy map[string]any
	if json.Unmarshal(upstream, &old) != nil || json.Unmarshal(generated, &newPolicy) != nil {
		t.Fatal("invalid policy")
	}
	n := len(old["syscalls"].([]any))
	all := newPolicy["syscalls"].([]any)
	if len(all) != n+4 {
		t.Fatal("unexpected rule count")
	}
	newPolicy["syscalls"] = all[:n]
	if !reflect.DeepEqual(old, newPolicy) {
		t.Fatal("upstream policy modified")
	}
	for i, test := range []struct {
		call string
		arg  int
	}{
		{"clone", 0x10000011}, {"clone", 0x70000011}, {"clone", 0x20000011}, {"unshare", 0x10000000},
	} {
		rule := all[n+i].(map[string]any)
		delete(rule, "comment")
		want := map[string]any{
			"names": []any{test.call}, "action": "SCMP_ACT_ALLOW",
			"args":     []any{map[string]any{"index": float64(0), "op": "SCMP_CMP_EQ", "value": float64(test.arg)}},
			"includes": map[string]any{"arches": []any{"amd64", "arm64"}},
		}
		if !reflect.DeepEqual(rule, want) {
			t.Fatal("unexpected extra rule", rule)
		}
	}
	if _, e := desktopPolicy([]byte(`{"defaultAction":"SCMP_ACT_ALLOW","syscalls":[]}`)); e == nil {
		t.Fatal("unsafe baseline accepted")
	}
}
