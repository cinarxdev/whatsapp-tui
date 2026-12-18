package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func width(s string) int { return ansi.StringWidth(s) }
func cut(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}
func clean(s string) string {
	s = strings.ToValidUTF8(s, "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(c rune) rune {
		if c == '\n' {
			return c
		}
		if unicode.IsControl(c) || unicode.In(c, unicode.Bidi_Control) || c == 0x2028 || c == 0x2029 {
			return -1
		}
		return c
	}, ansi.Strip(s))
}
func single(s string) string { return strings.Join(strings.Fields(clean(s)), " ") }
func display(name, id string) string {
	if s := single(name); s != "" {
		return s
	}
	if s, _, _ := strings.Cut(single(id), "@"); s != "" {
		return s
	}
	return i18n.T("ui.unknown")
}

var accents = strings.NewReplacer("ı", "i", "ç", "c", "ğ", "g", "ö", "o", "ş", "s", "ü", "u")

func fold(s string) string {
	return accents.Replace(strings.ToLower(s))
}
func wrap(s string, w int) []string {
	return strings.Split(ansi.Wrap(clean(s), max(1, w), ""), "\n")
}
func sameDay(a, b time.Time) bool {
	a, b = a.Local(), b.Local()
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}
func day(d, now time.Time, short bool) string {
	d, now = d.Local(), now.Local()
	if sameDay(d, now) {
		if short {
			return d.Format("15:04")
		}
		return i18n.T("ui.today")
	}
	if sameDay(d, now.AddDate(0, 0, -1)) {
		if short {
			return i18n.T("ui.yesterdayShort")
		}
		return i18n.T("ui.yesterday")
	}
	if short {
		if d.After(now.AddDate(0, 0, -7)) {
			return strings.Fields(i18n.T("ui.weekShort"))[d.Weekday()]
		}
		return d.Format(i18n.T("ui.shortDate"))
	}
	month, weekday := dateNames(d)
	return i18n.T("ui.date", d.Day(), month, weekday)
}
func dateNames(d time.Time) (string, string) {
	return strings.Fields(i18n.T("ui.months"))[d.Month()-1], strings.Fields(i18n.T("ui.week"))[d.Weekday()]
}

func lastSeen(at, now time.Time) string {
	clock := at.Local().Format("15:04")
	if sameDay(at, now) {
		return i18n.T("ui.lastSeen", clock)
	}
	if sameDay(at, now.Local().AddDate(0, 0, -1)) {
		return i18n.T("ui.lastSeenYesterday", clock)
	}
	return i18n.T("ui.lastSeenDate", day(at, now, false), clock)
}
func duration(d time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}
func clamp(i, n int) int { return max(0, min(i, n)) }

func plural(key string, count int) string {
	if count == 1 {
		return i18n.T(key+".one", count)
	}
	return i18n.T(key+".many", count)
}
