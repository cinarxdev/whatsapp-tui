package i18n

import (
	"sort"
	"testing"
)

func TestFallbacks(t *testing.T) {
	Add(map[string][2]string{"test.hello": {"Merhaba %s", "Hello %s"}, "test.only": {"Yalnız Türkçe", ""}})
	Set(English)
	defer Set("")
	if got := T("test.hello", "Ece"); got != "Hello Ece" {
		t.Fatal(got)
	}
	if got := T("test.only"); got != "Yalnız Türkçe" {
		t.Fatal(got)
	}
	if got := T("test.unknown"); got != "test.unknown" {
		t.Fatal(got)
	}
	Set(Turkish)
	if got := T("test.hello", "Ece"); got != "Merhaba Ece" {
		t.Fatal(got)
	}
}

func TestPick(t *testing.T) {
	for in, want := range map[string]string{"tr-TR": Turkish, "tr_TR.UTF-8": Turkish, "en-US": English, "de-DE": English} {
		if got := pick(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestCatalogsComplete(t *testing.T) {
	missing := Missing()
	sort.Strings(missing)
	for _, k := range missing {
		if k != "test.only" {
			t.Errorf("no English text for %q", k)
		}
	}
}
