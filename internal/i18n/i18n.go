package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	Turkish = "tr"
	English = "en"
)

var (
	lang     atomic.Value
	mu       sync.RWMutex
	catalogs = map[string]map[string]string{Turkish: {}, English: {}}
)

func init() { lang.Store(Detect()) }

func Add(entries map[string][2]string) {
	mu.Lock()
	defer mu.Unlock()
	for key, text := range entries {
		catalogs[Turkish][key] = text[0]
		catalogs[English][key] = text[1]
	}
}

func Set(l string) {
	if l != Turkish && l != English {
		l = Detect()
	}
	lang.Store(l)
}

func Lang() string { return lang.Load().(string) }

func T(key string, args ...any) string {
	mu.RLock()
	text, ok := catalogs[Lang()][key]
	if !ok || text == "" {
		text, ok = catalogs[Turkish][key]
	}
	mu.RUnlock()
	if !ok {
		text = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(text, args...)
	}
	return text
}

func Detect() string {
	for _, v := range []string{os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG")} {
		if v != "" && v != "C" && v != "POSIX" {
			return pick(v)
		}
	}
	if l := systemLanguage(); l != "" {
		return pick(l)
	}
	return English
}

func pick(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "tr") {
		return Turkish
	}
	return English
}

func Missing() []string {
	mu.RLock()
	defer mu.RUnlock()
	var out []string
	for k, v := range catalogs[Turkish] {
		if catalogs[English][k] == "" && v != "" {
			out = append(out, k)
		}
	}
	return out
}
