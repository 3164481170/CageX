package main

import (
	"encoding/json"
	"fmt"
)

// Only these four complete flag words were needed by Chromium and Electron.
// Keep upstream fields as raw JSON so that architecture and capability filters
// survive updates. The generated policy is scoped to the workbench in Compose.
func desktopPolicy(upstream []byte) ([]byte, error) {
	var policy map[string]json.RawMessage
	if err := json.Unmarshal(upstream, &policy); err != nil {
		return nil, err
	}
	var rules []json.RawMessage
	if string(policy["defaultAction"]) != `"SCMP_ACT_ERRNO"` || json.Unmarshal(policy["syscalls"], &rules) != nil || len(rules) == 0 {
		return nil, fmt.Errorf("无效的 Docker seccomp 基准配置")
	}
	const (
		newUser = 0x10000000
		newPID  = 0x20000000
		newNet  = 0x40000000
		sigCHLD = 17 // Linux amd64 and arm64
	)
	for _, r := range []struct {
		name    string
		flags   int
		purpose string
	}{
		{"clone", newUser | sigCHLD, "user namespace probe"},
		{"clone", newUser | newPID | newNet | sigCHLD, "isolated zygote"},
		{"clone", newPID | sigCHLD, "isolated renderer"},
		{"unshare", newUser, "nested Chromium sandbox"},
	} {
		rule, err := json.Marshal(map[string]any{
			"names": []string{r.name}, "action": "SCMP_ACT_ALLOW",
			"args":     []map[string]any{{"index": 0, "op": "SCMP_CMP_EQ", "value": r.flags}},
			"includes": map[string][]string{"arches": {"amd64", "arm64"}},
			"comment":  "CageX: " + r.purpose,
		})
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	data, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	policy["syscalls"] = data
	return json.MarshalIndent(policy, "", "  ")
}
