package tui

import (
	"reflect"
	"regexp"
	"testing"
)

func TestThemes(t *testing.T) {
	hex := regexp.MustCompile(`^#[0-9A-F]{6}$`)
	seen := map[string]bool{}
	id := themeOrder[0]
	for range themeOrder {
		if seen[id] {
			t.Fatalf("theme %s repeats before the cycle ends", id)
		}
		seen[id] = true
		p := palette(id)
		v := reflect.ValueOf(p)
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Kind() == reflect.String && !hex.MatchString(f.String()) {
				t.Fatalf("%s: bad color %q", id, f.String())
			}
		}
		for _, c := range p.names {
			if !hex.MatchString(c) {
				t.Fatalf("%s: bad name color %q", id, c)
			}
		}
		if themeName(id) == "" {
			t.Fatalf("%s has no name", id)
		}
		id = nextTheme(id)
	}
	if id != themeOrder[0] {
		t.Fatalf("cycle ends at %s", id)
	}
	if nextTheme("unknown") != themeOrder[0] {
		t.Fatal("unknown theme does not fall back")
	}
}
