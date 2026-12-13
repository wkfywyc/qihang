// Package discover finds local AI desktop applications. The scan itself is
// platform specific (windows.go / linux.go, isolated by build tags); this file
// holds the shared rule set, merge logic and drop-entry parsing contract.
package discover

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"

	"qihang/internal/model"
)

// Keywords is the rule library. Matching is case-insensitive and applied to
// display name + target path + Exec + Comment so renamed shortcuts still hit.
// add/remove entries here (or via CONTRIBUTING PRs), no platform code changes.
// Tuning note: bare "gpt" / "agent" / "cherry" / "ai studio" were removed.
// They are substrings of countless unrelated product names and produced more
// false tiles than real hits. Prefer official full product names instead.
var Keywords = []string{
	"deepseek", "harness", "workbuddy", "work buddy", "豆包", "doubao", "元宝", "yuanbao",
	"扣子", "coze", "trae", "cursor", "windsurf", "cline", "roo code", "codex",
	"claude", "copilot", "claude code", "cherry studio", "lm studio", "ollama",
	"anythingllm", "dify", "n8n", "chatwise", "chatbox", "lobechat", "lobe chat",
	"nextchat", "openai", "通义", "qwen", "灵码", "lingma", "codebuddy", "codegeex",
	"marscode", "kimi", "moonshot", "智谱", "bigmodel", "glm", "文心", "qianfan",
	"qianfan cli", "百炼", "bailian", "comate", "混元", "hunyuan", "hy ai studio",
	"硅基", "siliconflow", "bolt", "aider", "continue", "gemini", "grok", "perplexity",
	"阶跃", "stepfun", "step code", "minimax", "讯飞", "xfyun", "spark", "即梦", "可灵", "kling",
	"秘塔", "metaso", "notebooklm", "devin", "zed", "qoder", "ima.copilot",
	"腾讯文档", "wps ai", "writesonic", "jan", "gpt4all", "open webui", "openwebui",
	"zcode", "autoclaw",
}

var (
	extraMu sync.RWMutex
	extra   []string
)

// SetExtraKeywords replaces the user-editable part of the rule library. It is
// called on startup and after every settings change, so adding a rule never
// requires a rebuild. Empty/duplicate entries are dropped; matching is still
// case-insensitive substring matching against name + path + Exec + description.
func SetExtraKeywords(in []string) {
	// Build a clean slice first, then swap it under the lock so a concurrent
	// scan never observes a partially populated rule list.
	seen := map[string]bool{}
	clean := make([]string, 0, len(in))
	for _, k := range in {
		v := strings.ToLower(strings.TrimSpace(k))
		if v == "" || len([]rune(v)) > 64 || seen[v] {
			continue
		}
		seen[v] = true
		clean = append(clean, v)
	}
	extraMu.Lock()
	extra = clean
	extraMu.Unlock()
}

// KeywordList returns built-in rules first, then user-added ones.
func KeywordList() []string {
	extraMu.RLock()
	defer extraMu.RUnlock()
	out := make([]string, 0, len(Keywords)+len(extra))
	out = append(out, Keywords...)
	out = append(out, extra...)
	return out
}

// helperName: helper shortcuts inside an AI app's folder are not AI apps.
// The first field is always the display name at every call site.
func helperName(name string) bool {
	s := strings.ToLower(name)
	for _, h := range []string{"卸载", "uninstall", "删除", "remove", "修复", "repair", "帮助", "help", "readme"} {
		if strings.Contains(s, h) {
			return true
		}
	}
	return false
}

// Field pairs a metadata value with the label reported by Explain. Both
// IsAIApp and Explain go through the same normalisation, so "why did this
// tile appear" can never disagree with the rule that actually matched.
type Field struct {
	Label string
	Value string
}

// Explain returns the first keyword that matched and the label of the field
// it matched in. Path fields are reduced to their file name first: matching
// the whole path turned "deepseek-harness\\default-workspace\\Godot.exe.lnk"
// into an AI app. Empty labels are fine for callers that only need a bool.
func Explain(fields ...Field) (keyword, field string) {
	if len(fields) > 0 && helperName(fields[0].Value) {
		return "", ""
	}
	parts := make([]Field, 0, len(fields))
	for _, f := range fields {
		v := strings.ToLower(strings.TrimSpace(f.Value))
		if v == "" {
			continue
		}
		if i := strings.LastIndexAny(v, `/\`); i >= 0 {
			v = v[i+1:]
		}
		parts = append(parts, Field{Label: f.Label, Value: v})
	}
	for _, k := range KeywordList() {
		lk := strings.ToLower(k)
		for _, f := range parts {
			if strings.Contains(f.Value, lk) {
				return k, f.Label
			}
		}
	}
	return "", ""
}

// IsAIApp applies the built-in plus user rules to all available metadata.
func IsAIApp(fields ...string) bool {
	fs := make([]Field, 0, len(fields))
	for _, f := range fields {
		fs = append(fs, Field{Value: f})
	}
	k, _ := Explain(fs...)
	return k != ""
}

// ID creates a stable, path-based identifier. Manual entries keep their ID
// across rescans so renames and hidden flags do not drift.
func ID(path string) string {
	h := sha1.Sum([]byte(strings.ToLower(strings.TrimSpace(path))))
	return "app:" + hex.EncodeToString(h[:])[:16]
}

// Scan runs the platform-specific three-level discovery.
func Scan() ([]model.AppInfo, error) {
	apps, err := scan()
	// A single unreadable shortcut / malformed .desktop must never throw away
	// the entries we did find. Only fail when there is nothing at all.
	if err != nil && len(apps) == 0 {
		return nil, fmt.Errorf("platform discovery: %w", err)
	}
	return Dedup(apps), nil
}

// ParseOne turns a dropped .lnk / .desktop (or a manually chosen file) into an
// AppInfo. The platform implementation validates the target exists.
func ParseOne(path string) (model.AppInfo, error) {
	a, err := parseOne(path)
	if err != nil {
		return model.AppInfo{}, fmt.Errorf("parse %q: %w", path, err)
	}
	if a.ID == "" {
		a.ID = ID(path)
	}
	a.Source = "drop"
	a.IsManual = true
	return a, nil
}

// appKey groups a desktop shortcut, a Start Menu shortcut and a registry
// entry that all point into the same install directory into one app identity.
// Path-based IDs alone cannot do this: each .lnk has its own ID.
func appKey(a model.AppInfo) string {
	p := a.Target
	if p == "" {
		p = a.Path
	}
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[:i]
	}
	p = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(p)), "/", `\`)
	p = strings.TrimRight(p, `\`)
	if p == "" {
		return "id:" + a.ID
	}
	return p
}

// iconScore picks the most useful record when several sources describe one
// app: an explicit executable icon hint beats a bare shortcut, and an already
// extracted image beats a missing one.
func iconScore(a model.AppInfo) int {
	if a.IsManual {
		return 1000
	}
	s := 0
	h := strings.ToLower(a.IconHint)
	if strings.Contains(h, ".exe") {
		s += 4
	}
	if h != "" {
		s += 2
	}
	if a.Source == "registry" {
		s += 1
	}
	if a.IconData != "" {
		s += 3
	}
	return s
}

// Dedup collapses duplicate app identities (keeping the best icon source)
// and sorts by display name.
func Dedup(in []model.AppInfo) []model.AppInfo {
	index := map[string]int{}
	out := make([]model.AppInfo, 0, len(in))
	for _, a := range in {
		if a.ID == "" {
			continue
		}
		k := appKey(a)
		if i, ok := index[k]; ok {
			if iconScore(a) > iconScore(out[i]) {
				out[i] = a
			}
			continue
		}
		index[k] = len(out)
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// Merge combines manual entries with a fresh scan, applies hidden/renames,
// preserves already-extracted icon data and never loses user data on startup.
func Merge(scanned, manual []model.AppInfo, cfg *model.Config, lang string) []model.AppInfo {
	hidden := map[string]bool{}
	for _, id := range cfg.Hidden {
		hidden[id] = true
	}
	seen := map[string]bool{}
	out := make([]model.AppInfo, 0, len(scanned)+len(manual))

	add := func(a model.AppInfo) {
		if a.ID == "" || hidden[a.ID] {
			return
		}
		k := appKey(a)
		if seen[k] {
			return
		}
		seen[k] = true
		if n, ok := cfg.Renames[a.ID]; ok && strings.TrimSpace(n) != "" {
			a.Name = n
		}
		out = append(out, a)
	}
	for _, m := range manual {
		add(m)
	}
	for _, s := range scanned {
		add(s)
	}
	_ = lang // reserved for locale-aware collation
	return out
}
