package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
	"github.com/rivo/uniseg"
)

type draft struct {
	beforeEdit            *draft
	tags                  []tag
	dismissed             bool
	input                 string
	cursor                int
	reply, edit           wacli.Message
	files                 []media.FileInfo
	asDoc                 bool
	fileStart, completion int
}
type inputLine struct {
	start int
	text  string
}

func splitLines(v string, w int) []inputLine {
	var out []inputLine
	start, col := 0, 0
	g := uniseg.NewGraphemes(v)
	for g.Next() {
		a, b := g.Positions()
		if g.Str() == "\n" {
			out = append(out, inputLine{start, v[start:a]})
			start, col = b, 0
			continue
		}
		n := width(g.Str())
		if col > 0 && col+n > w {
			out = append(out, inputLine{start, v[start:a]})
			start, col = a, 0
		}
		col += n
	}
	out = append(out, inputLine{start, v[start:]})
	if col >= w {
		out = append(out, inputLine{len(v), ""})
	}
	return out
}
func (m *Model) inputLines() []inputLine {
	w := m.w - m.sidebarWidth()
	if w == 0 {
		w = m.w
	}
	return splitLines(m.input, max(2, w-16))
}
func (m *Model) cursorLine(lines []inputLine) int {
	for i := len(lines) - 1; i > 0; i-- {
		if m.cursor >= lines[i].start {
			return i
		}
	}
	return 0
}
func byteAt(s string, col int) int {
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		col -= width(g.Str())
		if col < 0 {
			a, _ := g.Positions()
			return a
		}
	}
	return len(s)
}
func prev(s string, i int) int {
	g := uniseg.NewGraphemes(s[:i])
	p := 0
	for g.Next() {
		p, _ = g.Positions()
	}
	return p
}
func next(s string, i int) int {
	g := uniseg.NewGraphemes(s[i:])
	if !g.Next() {
		return len(s)
	}
	_, b := g.Positions()
	return i + b
}
func pop(s string) string          { return s[:prev(s, len(s))] }
func (m *Model) setInput(s string) { m.tags = nil; m.replace(0, len(m.input), clean(s)) }
func (m *Model) insert(s string) {
	m.replace(m.cursor, m.cursor, clean(s))
	m.startedTyping()
}
func typed(k tea.KeyMsg) string {
	if k.Alt {
		return ""
	}
	if k.Type == tea.KeySpace {
		return " "
	}
	if k.Type == tea.KeyRunes {
		return clean(string(k.Runes))
	}
	return ""
}
func (m *Model) editKey(k tea.KeyMsg) {
	key := k.String()
	if options := m.suggestions(); len(options) > 0 {
		m.completion = clamp(m.completion, len(options)-1)
		switch key {
		case "up", "down":
			d := 1
			if key == "up" {
				d = -1
			}
			m.completion = (m.completion + d + len(options)) % len(options)
			return
		case "right":
			m.complete(options[m.completion])
			return
		case "enter":
			if m.input != options[m.completion] {
				m.complete(options[m.completion])
				return
			}
		}
	}
	switch key {
	case "enter":
		m.submit()
	case "ctrl+j", "alt+enter":
		m.insert("\n")
	case "left":
		m.cursor = prev(m.input, m.cursor)
	case "right":
		m.cursor = next(m.input, m.cursor)
	case "ctrl+a":
		m.cursor = 0

	case "backspace", "ctrl+h":
		if m.cursor > 0 {
			m.erase(true)
			m.startedTyping()
		} else if len(m.files) > 0 {
			m.removeFile(len(m.files) - 1)
		}
	case "delete":
		m.erase(false)
		m.startedTyping()
	case "up", "down", "home", "end":
		if m.input == "" && key == "up" {
			m.selectVisible(true)
			return
		}
		lines := m.inputLines()
		i := m.cursorLine(lines)
		l := lines[i]
		if key == "home" {
			m.cursor = l.start
			return
		}
		if key == "end" {
			if m.input == "" && m.enabled("scroll") {
				m.jumpLatest()
			}
			m.cursor = l.start + len(l.text)
			return
		}
		col := width(m.input[l.start:m.cursor])
		if key == "up" {
			i--
		} else {
			i++
		}
		if i >= 0 && i < len(lines) {
			m.cursor = lines[i].start + byteAt(lines[i].text, col)
		}
	case "alt+d":
		m.asDoc = !m.asDoc
	default:
		if v := typed(k); v != "" {
			m.insert(v)
		}
	}
}
func (m *Model) suggestions() []string {
	if m.focus != box || m.edit.ID != "" || len(m.files) > 0 || !strings.HasPrefix(m.input, "/") || strings.ContainsAny(m.input, " \n") {
		return nil
	}
	var out []string
	for _, c := range commands {
		v := i18n.T("ui.command." + c.key)
		if !strings.HasPrefix(v, m.input) {
			if strings.HasPrefix(c.tr, m.input) {
				v = c.tr
			} else {
				v = c.en
			}
		}
		if strings.HasPrefix(v, m.input) {
			out = append(out, v)
		}
	}
	return out
}
func (m *Model) complete(v string) {
	m.setInput(v + " ")
}

func (m *Model) restoreEdit() {
	if m.beforeEdit != nil {
		m.draft = *m.beforeEdit
	} else if m.edit.ID != "" {
		m.draft = draft{}
	}
}
