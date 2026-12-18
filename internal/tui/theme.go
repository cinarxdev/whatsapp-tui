package tui

import (
	"fmt"
	"strconv"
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
	}
	return t
}
func (t theme) member(jid string) string {
	var n uint32
	for _, c := range jid {
		n = n*31 + uint32(c)
	}
	return t.names[n%6]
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
