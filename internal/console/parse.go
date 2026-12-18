package console

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

type Capabilities struct{ Sixel bool }

const pasteStart, pasteEnd = "\x1b[200~", "\x1b[201~"

func parse(s string, flush bool) (msgs []tea.Msg, rest string) {
	if !strings.Contains(s, "\x1b") && pastedLines(s) {
		return []tea.Msg{paste(s)}, ""
	}
	for s != "" {
		if body, ok := strings.CutPrefix(s, pasteStart); ok {
			text, after, done := strings.Cut(body, pasteEnd)
			if !done && !flush {
				return msgs, s
			}
			msgs = append(msgs, paste(text))
			s = after
			continue
		}
		if s[0] == '\x1b' {
			msg, n := escape(s)
			if n == 0 {
				if !flush {
					return msgs, s
				}
				msg, n = tea.KeyMsg{Type: tea.KeyEsc}, 1
			}
			if msg != nil {
				msgs = append(msgs, msg)
			}
			s = s[n:]
			continue
		}
		msg, n := plain(s)
		if msg != nil {
			msgs = append(msgs, msg)
		}
		s = s[n:]
	}
	return msgs, ""
}

func pastedLines(s string) bool {
	i := strings.IndexAny(s, "\r\n")
	return i >= 0 && strings.TrimRight(s[i:], "\r\n") != "" && strings.TrimLeft(s, "\r\n") != ""
}

func paste(s string) tea.Msg {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s), Paste: true}
}

func plain(s string) (tea.Msg, int) {
	if c := s[0]; c < 0x20 || c == 0x7f {
		return tea.KeyMsg{Type: tea.KeyType(c)}, 1
	}
	cluster, _, _, _ := uniseg.FirstGraphemeClusterInString(s, -1)
	runes := []rune(cluster)
	switch {
	case cluster == " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: runes}, 1
	case unicode.IsControl(runes[0]) || runes[0] == unicode.ReplacementChar:
		return nil, len(cluster)
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: runes}, len(cluster)
}

func escape(s string) (tea.Msg, int) {
	if len(s) == 1 {
		return nil, 0
	}
	switch s[1] {
	case '[':
		end := 2
		for end < len(s) && (s[end] < 0x40 || s[end] > 0x7e) {
			end++
		}
		if end == len(s) {
			return nil, 0
		}
		return csi(s[2:end], s[end]), end + 1
	case 'O':
		if len(s) == 2 {
			return nil, 0
		}
		return csi("", s[2]), 3
	case '\x1b':
		return tea.KeyMsg{Type: tea.KeyEsc}, 1
	}
	msg, n := plain(s[1:])
	if k, ok := msg.(tea.KeyMsg); ok {
		k.Alt = true
		return k, n + 1
	}
	return msg, n + 1
}

func csi(params string, final byte) tea.Msg {
	if p, ok := strings.CutPrefix(params, "<"); ok && (final == 'M' || final == 'm') {
		return mouse(p, final == 'm')
	}
	if p, ok := strings.CutPrefix(params, "?"); ok && final == 'c' {
		return Capabilities{Sixel: slices.Contains(strings.Split(p, ";"), "4")}
	}
	if final == 't' {
		return nil
	}
	var n [2]int
	for i, p := range strings.SplitN(params, ";", 3) {
		if i < len(n) {
			n[i], _ = strconv.Atoi(p)
		}
	}
	switch final {
	case 'I':
		return tea.FocusMsg{}
	case 'O':
		return tea.BlurMsg{}
	case 'Z':
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	}
	name := string(final)
	if final == '~' {
		name = strconv.Itoa(n[0])
	}
	k, ok := keys[name]
	if !ok {
		return nil
	}
	mod := max(n[1]-1, 0)
	msg := tea.KeyMsg{Type: k[0], Alt: mod&2 != 0}
	if i := mod&1 | mod>>1&2; i < len(k) && k[i] != 0 {
		msg.Type = k[i]
	}
	return msg
}

var keys = map[string][]tea.KeyType{
	"A": {tea.KeyUp, tea.KeyShiftUp, tea.KeyCtrlUp, tea.KeyCtrlShiftUp},
	"B": {tea.KeyDown, tea.KeyShiftDown, tea.KeyCtrlDown, tea.KeyCtrlShiftDown},
	"C": {tea.KeyRight, tea.KeyShiftRight, tea.KeyCtrlRight, tea.KeyCtrlShiftRight},
	"D": {tea.KeyLeft, tea.KeyShiftLeft, tea.KeyCtrlLeft, tea.KeyCtrlShiftLeft},
	"H": {tea.KeyHome, tea.KeyShiftHome, tea.KeyCtrlHome, tea.KeyCtrlShiftHome},
	"F": {tea.KeyEnd, tea.KeyShiftEnd, tea.KeyCtrlEnd, tea.KeyCtrlShiftEnd},
	"1": {tea.KeyHome}, "4": {tea.KeyEnd}, "2": {tea.KeyInsert}, "3": {tea.KeyDelete},
	"5": {tea.KeyPgUp, 0, tea.KeyCtrlPgUp}, "6": {tea.KeyPgDown, 0, tea.KeyCtrlPgDown},
	"P": {tea.KeyF1}, "Q": {tea.KeyF2}, "R": {tea.KeyF3}, "S": {tea.KeyF4},
	"11": {tea.KeyF1}, "12": {tea.KeyF2}, "13": {tea.KeyF3}, "14": {tea.KeyF4}, "15": {tea.KeyF5},
	"17": {tea.KeyF6}, "18": {tea.KeyF7}, "19": {tea.KeyF8}, "20": {tea.KeyF9}, "21": {tea.KeyF10},
	"23": {tea.KeyF11}, "24": {tea.KeyF12},
}

func mouse(params string, release bool) tea.Msg {
	p := strings.Split(params, ";")
	if len(p) != 3 {
		return nil
	}
	b, err1 := strconv.Atoi(p[0])
	x, err2 := strconv.Atoi(p[1])
	y, err3 := strconv.Atoi(p[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	m := tea.MouseMsg{X: x - 1, Y: y - 1, Shift: b&4 != 0, Alt: b&8 != 0, Ctrl: b&16 != 0}
	switch {
	case b&64 != 0:
		m.Button = tea.MouseButtonWheelUp + tea.MouseButton(b&3)
	case b&3 == 3:
		m.Button = tea.MouseButtonNone
	default:
		m.Button = tea.MouseButtonLeft + tea.MouseButton(b&3)
	}
	switch {
	case b&32 != 0:
		m.Action = tea.MouseActionMotion
	case release:
		m.Action = tea.MouseActionRelease
	}
	return m
}
