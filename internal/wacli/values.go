package wacli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func records(raw json.RawMessage, key string) []map[string]any {
	var list []map[string]any
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	_ = json.Unmarshal(obj[key], &list)
	return list
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func boolOf(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}

func intOf(m map[string]any, key string) int {
	f, _ := m[key].(float64)
	return int(f)
}

func timeOf(m map[string]any, key string) time.Time {
	switch v := m[key].(type) {
	case string:
		if t, err := time.Parse(time.RFC3339, v); err == nil && t.Unix() > 0 {
			return t.Local()
		}
	case float64:
		if v > 0 {
			return time.Unix(int64(v), 0)
		}
	}
	return time.Time{}
}

func isMostlyDigits(s string) bool {
	digits := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits++
		} else if !strings.ContainsRune("+ -()", r) {
			return false
		}
	}
	return digits >= 7
}

func FormatPhone(raw string) string {
	user := userPart(strings.TrimSpace(raw))
	d := strings.NewReplacer("+", "", " ", "", "-", "", "(", "", ")", "").Replace(user)
	if _, err := strconv.ParseUint(d, 10, 64); err != nil {
		return user
	}
	switch {
	case len(d) == 12 && strings.HasPrefix(d, "90"):
		return fmt.Sprintf("+90 %s %s %s %s", d[2:5], d[5:8], d[8:10], d[10:])
	case len(d) >= 8:
		return "+" + d
	}
	return d
}
