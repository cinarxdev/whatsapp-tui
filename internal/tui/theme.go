package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type theme struct {
	base, side, field, out, outSel, inSel, panel string
	text, muted, dim, green, amber, blue, red    string
	names                                        [6]string
}

func palette(name string) theme {
	t := theme{
		"#101413", "#161B1A", "#222927", "#1F4A3D", "#2A6351", "#2F3936", "#303B38",
		"#E9EDEA", "#95A19C", "#66716D", "#4CC38A", "#F2B84B", "#6CB6E8", "#E5786D",
		[6]string{"#82C9F5", "#F19CBC", "#84DCC3", "#D5B4F1", "#EBBC96", "#B9CE8B"},
	}
	switch name {
	case "gece":
		t.base, t.side, t.field, t.inSel = "#000000", "#0B0F0F", "#171D1C", "#2C3534"
		t.panel = "#242D2B"
	case "acik":
		return theme{
			"#F6F8F7", "#E9EEEB", "#EDF2F0", "#D6F2E4", "#BCE7D3", "#D9E3E0", "#FFFFFF",
			"#152923", "#40584F", "#586C64", "#006B47", "#985100", "#095D9C", "#AF3026",
			[6]string{"#205F91", "#983561", "#116B61", "#70428D", "#874222", "#4B671E"},
		}
	case "dracula":
		return theme{
			"#282A36", "#21222C", "#343746", "#44375E", "#574779", "#3B3E50", "#2F3141",
			"#F8F8F2", "#B4B8D3", "#6272A4", "#50FA7B", "#FFB86C", "#8BE9FD", "#FF5555",
			[6]string{"#FF79C6", "#BD93F9", "#8BE9FD", "#50FA7B", "#FFB86C", "#F1FA8C"},
		}
	case "catppuccin":
		return theme{
			"#1E1E2E", "#181825", "#313244", "#3D3557", "#4E4572", "#383A4F", "#262637",
			"#CDD6F4", "#A6ADC8", "#6C7086", "#A6E3A1", "#F9E2AF", "#89B4FA", "#F38BA8",
			[6]string{"#CBA6F7", "#F5C2E7", "#94E2D5", "#FAB387", "#89DCEB", "#B4BEFE"},
		}
	case "tokyonight":
		return theme{
			"#1A1B26", "#16161E", "#24283B", "#283457", "#36487D", "#2C3148", "#1F2233",
			"#C0CAF5", "#A9B1D6", "#565F89", "#9ECE6A", "#E0AF68", "#7AA2F7", "#F7768E",
			[6]string{"#7DCFFF", "#BB9AF7", "#73DACA", "#FF9E64", "#2AC3DE", "#9ECE6A"},
		}
	case "nord":
		return theme{
			"#2E3440", "#292E39", "#3B4252", "#3A5163", "#47657C", "#434C5E", "#343B49",
			"#ECEFF4", "#C3CAD6", "#7B88A1", "#A3BE8C", "#EBCB8B", "#88C0D0", "#BF616A",
			[6]string{"#88C0D0", "#B48EAD", "#8FBCBB", "#D08770", "#EBCB8B", "#81A1C1"},
		}
	case "gruvbox":
		return theme{
			"#282828", "#1D2021", "#3C3836", "#3D4A2C", "#4F5E36", "#45403D", "#32302F",
			"#EBDBB2", "#BDAE93", "#7C6F64", "#B8BB26", "#FABD2F", "#83A598", "#FB4934",
			[6]string{"#83A598", "#D3869B", "#8EC07C", "#FE8019", "#FABD2F", "#B8BB26"},
		}
	}
	return t
}

var themeOrder = []string{"koyu", "gece", "acik", "dracula", "catppuccin", "tokyonight", "nord", "gruvbox"}

func themeName(id string) string {
	switch id {
	case "koyu":
		return i18n.T("ui.dark")
	case "gece":
		return i18n.T("ui.night")
	case "acik":
		return i18n.T("ui.light")
	case "dracula":
		return "Dracula"
	case "catppuccin":
		return "Catppuccin"
	case "tokyonight":
		return "Tokyo Night"
	case "nord":
		return "Nord"
	case "gruvbox":
		return "Gruvbox"
	}
	return i18n.T("ui.dark")
}

func nextTheme(id string) string {
	for i, t := range themeOrder {
		if t == id {
			return themeOrder[(i+1)%len(themeOrder)]
		}
	}
	return themeOrder[0]
}
func (t theme) member(jid string) string {
	var n uint32
	for _, c := range jid {
		n = n*31 + uint32(c)
	}
	return t.names[n%6]
}
func parseHexColor(s string) (string, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' {
			continue
		}
		return "", false
	}
	return "#" + strings.ToUpper(s), true
}
func rgb(s string) string {
	n, _ := strconv.ParseUint(s[1:], 16, 32)
	return fmt.Sprintf("%d;%d;%d", n>>16, n>>8&255, n&255)
}
func blend(a, b string, p float64) string {
	if p <= 0 || a == b {
		return a
	}
	if p >= 1 {
		return b
	}
	x, _ := strconv.ParseUint(a[1:], 16, 32)
	y, _ := strconv.ParseUint(b[1:], 16, 32)
	var result uint64
	for shift := 0; shift <= 16; shift += 8 {
		left, right := float64(x>>shift&255), float64(y>>shift&255)
		result |= uint64(left+(right-left)*p+0.5) << shift
	}
	return fmt.Sprintf("#%06X", result)
}
