package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ResolveFallbackRulesPath resolves the JSON persistence path for fallback rules:
// explicit flag -> CHISEL_FALLBACK_RULES env -> fallback-rules.json beside authFile ->
// /app/config/fallback-rules.json if /app/config exists.
func ResolveFallbackRulesPath(explicit, authFile string) string {
	if p := strings.TrimSpace(explicit); p != "" {
		return p
	}
	if p := strings.TrimSpace(os.Getenv("CHISEL_FALLBACK_RULES")); p != "" {
		return p
	}
	if af := strings.TrimSpace(authFile); af != "" {
		return filepath.Join(filepath.Dir(af), "fallback-rules.json")
	}
	if info, err := os.Stat("/app/config"); err == nil && info.IsDir() {
		return "/app/config/fallback-rules.json"
	}
	return ""
}

// FallbackRulesFile returns the configured JSON persistence file path, or empty if disabled.
func (h *Hub) FallbackRulesFile() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rulesFilePath
}

// SetFallbackRulesFile configures JSON persistence for fallback rules and loads any
// existing rules from path. A missing file is treated as an empty rule set.
func (h *Hub) SetFallbackRulesFile(path string) (int, error) {
	path = strings.TrimSpace(path)
	h.mu.Lock()
	h.rulesFilePath = path
	h.mu.Unlock()

	if path == "" {
		return 0, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}

	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return 0, nil
	}

	var parsed []FallbackRule
	if trimmed[0] == '{' {
		var byRoute map[string]*FallbackRule
		if err := json.Unmarshal(trimmed, &byRoute); err != nil {
			return 0, err
		}
		for route, r := range byRoute {
			if r == nil {
				continue
			}
			if strings.TrimSpace(r.Route) == "" {
				r.Route = route
			}
			parsed = append(parsed, *r)
		}
	} else {
		if err := json.Unmarshal(trimmed, &parsed); err != nil {
			return 0, err
		}
	}

	h.mu.Lock()
	loaded := 0
	for _, r := range parsed {
		r.Route = strings.TrimSpace(r.Route)
		if r.Route == "" {
			continue
		}
		switch r.Mode {
		case "last_valid", "zero", "custom":
		default:
			r.Mode = "last_valid"
		}
		h.fallbackRules[r.Route] = r.clone()
		loaded++
	}
	h.mu.Unlock()

	return loaded, nil
}

func (h *Hub) saveFallbackRules() error {
	h.rulesSaveMu.Lock()
	defer h.rulesSaveMu.Unlock()

	h.mu.RLock()
	path := h.rulesFilePath
	if path == "" {
		h.mu.RUnlock()
		return nil
	}
	rules := make([]FallbackRule, 0, len(h.fallbackRules))
	for _, r := range h.fallbackRules {
		if r != nil {
			rules = append(rules, *r.clone())
		}
	}
	h.mu.RUnlock()

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].Route < rules[j].Route
	})

	data, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".fallback-rules-*.tmp")
	if err == nil {
		tmpName := tmp.Name()
		_, wErr := tmp.Write(data)
		cErr := tmp.Close()
		_ = os.Chmod(tmpName, 0644)
		if wErr == nil && cErr == nil {
			if rErr := os.Rename(tmpName, path); rErr == nil {
				return nil
			}
		}
		_ = os.Remove(tmpName)
	}

	return os.WriteFile(path, data, 0644)
}
