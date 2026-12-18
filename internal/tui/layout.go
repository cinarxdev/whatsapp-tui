package tui

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/rivo/uniseg"
)

type rect struct{ x, y, w, h int }

func (r rect) end() int               { return r.y + r.h }
func (r rect) right() int             { return r.x + r.w }
func (r rect) contains(x, y int) bool { return x >= r.x && y >= r.y && x < r.right() && y < r.end() }
func (r rect) clip(b rect) rect {
	x, y := max(r.x, b.x), max(r.y, b.y)
	return rect{x, y, max(0, min(r.right(), b.right())-x), max(0, min(r.end(), b.end())-y)}
}

type target struct {
	action, id string
	index      int
}
type hit struct {
	rect
	target
}
type run struct {
	x, w          int
	s, style, url string
}
type screen struct {
	rect
	rows         [][]run
	hits         []hit
	styles       map[[3]string]string
	images       []image
	layer        int
	holdPictures bool
	base         string
}

type image struct {
	rect
	sixel string
	layer int
}

func (s *screen) image(r, clip rect, sixel string) {
	if s.holdPictures && sixel != "" {
		s.fill(r.clip(clip), s.base)
		return
	}
	if sixel == "" || r.w <= 0 || r.h <= 0 || r.clip(clip) != r || r.clip(s.rect) != r || r.end() >= s.h {
		return
	}
	s.images = append(s.images, image{r, sixel, s.layer})
}

func (s *screen) cover(r rect) {
	if len(s.images) == 0 {
		return
	}
	s.images = slices.DeleteFunc(s.images, func(i image) bool { return i.layer <= s.layer && i.clip(r).w > 0 && i.clip(r).h > 0 })
}

func newScreen(w, h int, bg string) *screen {
	s := &screen{rect: rect{0, 0, w, h}, rows: make([][]run, h), styles: make(map[[3]string]string), base: bg}
	s.fill(s.rect, bg)
	return s
}
func (s *screen) mark(r rect, action, id string, i int) {
	r = r.clip(s.rect)
	if r.w*r.h > 0 {
		s.hits = append(s.hits, hit{r, target{action, id, i}})
	}
}
func (s *screen) at(x, y int) hit {
	for i := len(s.hits) - 1; i >= 0; i-- {
		if s.hits[i].contains(x, y) {
			return s.hits[i]
		}
	}
	return hit{}
}
func (s *screen) fill(r rect, bg string) {
	r = r.clip(s.rect)
	line := strings.Repeat(" ", r.w)
	for y := r.y; y < r.end(); y++ {
		s.put(r.x, y, line, bg, bg, false)
	}
}
func (s *screen) put(x, y int, v, fg, bg string, bold bool) {
	s.putStyled(x, y, v, fg, bg, bold, decoration{})
}
func (s *screen) putStyled(x, y int, v, fg, bg string, bold bool, d decoration) {
	if y < 0 || y >= s.h || x < 0 || x >= s.w || v == "" {
		return
	}
	v = cut(v, s.w-x)
	s.cover(rect{x, y, width(v), 1})
	w := width(v)
	if w == 0 {
		return
	}
	weight := "0"
	if bold {
		weight = "0;1"
	}
	if d.italic {
		weight += ";3"
	}
	if d.strike {
		weight += ";9"
	}
	if d.url != "" {
		weight += ";4"
	}
	key := [3]string{fg, bg, weight}
	style := s.styles[key]
	if style == "" {
		style = "\x1b[" + weight + ";38;2;" + rgb(fg) + ";48;2;" + rgb(bg) + "m"
		s.styles[key] = style
	}
	row := s.rows[y]
	a, b := 0, len(row)
	for a < b && row[a].x+row[a].w <= x {
		a++
	}
	for b > a && row[b-1].x >= x+w {
		b--
	}
	var parts [3]run
	n := 0
	if a < b && row[a].x < x {
		old := row[a]
		old.w = x - old.x
		old.s = ansi.Truncate(old.s, old.w, "")
		old.s += strings.Repeat(" ", max(0, old.w-width(old.s)))
		parts[n] = old
		n++
	}
	parts[n] = run{x, w, v, style, d.url}
	n++
	if a < b && row[b-1].x+row[b-1].w > x+w {
		old := row[b-1]
		end := old.x + old.w
		old.s = ansi.Cut(old.s, x+w-old.x, old.w)
		old.x = x + w
		old.w = end - old.x
		if width(old.s) > old.w {
			old.s = ansi.Strip(old.s)
			for width(old.s) > old.w {
				old.s = old.s[next(old.s, 0):]
			}
		}
		old.s = strings.Repeat(" ", max(0, old.w-width(old.s))) + old.s
		parts[n] = old
		n++
	}
	size := len(row) + n - (b - a)
	if size > len(row) {
		row = append(row, make([]run, size-len(row))...)
	}
	copy(row[a+n:], row[b:])
	copy(row[a:], parts[:n])
	s.rows[y] = row[:size]
}

func (p run) writeTo(out *strings.Builder) {
	if len(p.s) == p.w || strings.Contains(p.s, "\x1b") || strings.Trim(p.s, "▀▄▁") == "" {
		out.WriteString(p.s)
		return
	}
	x := p.x
	g := uniseg.NewGraphemes(p.s)
	for g.Next() {
		v := g.Str()
		_, size := utf8.DecodeRuneInString(v)
		n := width(v)
		if n > 1 || size < len(v) {
			out.WriteString("\x1b[" + strconv.Itoa(max(1, n)) + "X\x1b[" + strconv.Itoa(x+1) + "G")
			out.WriteString(v)
			out.WriteString("\x1b[" + strconv.Itoa(x+n+1) + "G")
		} else {
			out.WriteString(v)
		}
		x += n
	}
}
func (s *screen) String() string {
	var out strings.Builder
	for y, row := range s.rows {
		if y > 0 {
			out.WriteByte('\n')
		}
		prev := ""
		for _, part := range row {
			if part.style != prev {
				out.WriteString(part.style)
				prev = part.style
			}
			if part.url != "" {
				out.WriteString("\x1b]8;;" + part.url + "\x1b\\")
			}
			part.writeTo(&out)
			if part.url != "" {
				out.WriteString("\x1b]8;;\x1b\\")
			}
			if strings.Contains(part.s, "\x1b") {
				prev = ""
			}
		}
		out.WriteString("\x1b[0m")
	}
	return out.String()
}
func (s *screen) center(r rect, y int, v, fg, bg string) {
	v = cut(v, r.w)
	s.put(r.x+(r.w-width(v))/2, y, v, fg, bg, false)
}
func (m *Model) button(x, y int, v, fg, bg, action string) {
	if m.hover.action == action {
		fg = m.t.amber
	}
	m.canvas.put(x, y, v, fg, bg, false)
	m.canvas.mark(rect{x, y, width(v), 1}, action, "", 0)
}

type layout struct {
	side, chat, view, box, strip rect
	listY, step, hint            int
}

func (m *Model) sidebarWidth() int {
	if m.s.HideChatList {
		return 0
	}
	if m.listOverlay {
		return min(38, m.w)
	}
	if w := m.fixedSidebar(); w > 0 {
		return w
	}
	if len(m.panes) == 1 && m.focus == list {
		return m.w
	}
	return 0
}
func (m *Model) measure() layout {
	h := m.h
	var l layout
	l.side = rect{0, 0, m.sidebarWidth(), h}
	l.chat = m.paneBounds()
	left, w := l.chat.x, l.chat.right()
	l.step, l.listY = 2, 4
	head, pad := 2, 0
	if len(m.panes) > 1 {
		head = 3
	}
	if h >= 30 {
		l.step, l.listY, head, pad = 3, 5, 3, 1
	}
	l.hint = -1
	bottom := h
	if m.s.ShowHints || m.notice() != "" {
		bottom--
		l.hint = bottom
	}
	bh := min(6, len(m.inputLines())) + 2*pad
	if m.recording() {
		bh = 1 + 2*pad
	}
	l.box = rect{left + 1, bottom - bh, max(0, w-left-2), bh}
	sh := min(m.stripHeight(), max(0, l.box.y-head-4))
	l.strip = rect{left, l.box.y - sh, w - left, sh}
	l.view = rect{left, head, w - left, max(1, l.strip.y-head)}
	return l
}
func (m *Model) View() string {
	if m.w <= 0 || m.h <= 0 {
		return ""
	}
	if m.canvas != nil {
		return m.frame
	}
	s := newScreen(m.w, m.h, m.t.base)
	m.canvas = s
	if m.login || !m.ready {
		msg := i18n.T("ui.checking")
		if m.login {
			msg = i18n.T("ui.login")
		}
		s.center(s.rect, m.h/2, msg, m.t.text, m.t.base)
		if m.toast != "" {
			s.center(s.rect, m.h/2+2, m.toast, m.t.red, m.t.base)
		}
	} else {
		if m.l.side.w > 0 && !m.listOverlay {
			m.sidebar()
		}
		m.eachPane(m.drawPane)
		if len(m.panes) > 1 {
			for _, p := range m.panes[1:] {
				s.fill(rect{p.l.chat.x - 1, 0, 1, m.h}, m.t.field)
			}
			if m.popup.kind != "info" && m.photo == "" {
				x := max(m.panes[0].l.chat.x+2, min(m.markerX(), m.w-3))
				s.put(x-2, m.l.view.y-1, "▁▁▁▁▁", m.t.green, m.t.base, false)
			}
		}
		if m.listOverlay {
			s.layer++
			m.sidebar()
			s.layer--
		}
		if m.popup.global() || m.closing.global() {
			m.drawOverlay(s.rect)
		}
	}
	m.publishPictures()
	return m.frame
}

func (m *Model) drawPane() {
	if m.hoverPane < 0 || m.hoverPane >= len(m.panes) || m.panes[m.hoverPane] != m.pane {
		hover := m.hover
		m.hover = target{}
		defer func() { m.hover = hover }()
	}
	l := m.l
	if l.chat.w > 0 {
		m.composer()
		m.drawStrip()
		m.chatView()
		if m.photo != "" {
			m.photoView()
		}
	}
	if m.popup.kind == "info" || m.closing.kind == "info" {
		m.drawOverlay(m.profileArea())
	}
	if l.chat.x == 0 && l.chat.w > 0 && l.side.w == 0 && m.photo == "" {
		m.button(0, 0, "≡", m.t.muted, m.t.base, "toggleList")
		m.canvas.mark(rect{0, 0, 2, 1}, "toggleList", "", 0)
	}
}
func (m *Model) drawOverlay(area rect) {
	s := m.canvas
	opacity := m.panelOpacity()
	s.dim(m.t, area, 0.6*opacity)
	s.layer++
	if !m.enabled("panel") && area == s.rect {
		s.images = nil
	}
	before := len(s.hits)
	if m.closing.kind != "" {
		m.popup = m.closing
	}
	s.holdPictures = opacity < 1
	m.drawPopup()
	s.holdPictures = false
	if len(s.hits) > before {
		s.dim(m.t, s.hits[before].rect, 1-opacity)
	}
	if m.closing.kind != "" {
		m.popup = panel{}
		s.hits = s.hits[:before]
	}
	s.layer--
}

func (m *Model) publishPictures() {
	s := m.canvas
	if m.pictureSink == nil {
		m.frame = s.String()
		return
	}
	var next map[rect]Picture
	if len(s.images) > 0 {
		next = make(map[rect]Picture, len(s.images))
	}
	pics := make([]Picture, 0, len(s.images))
	images := s.images
	s.images = nil
	for _, i := range images {
		p, ok := m.placements[i.rect]
		if !ok || p.Sixel != i.sixel {
			m.nextPicture++
			p = Picture{ID: m.nextPicture, X: i.x, Y: i.y, Cols: i.w, Rows: i.h, Sixel: i.sixel}
		}
		next[i.rect] = p
		pics = append(pics, p)
		span := p.Placeholder()
		for y := i.y; y < i.end(); y++ {
			s.put(i.x, y, span, m.t.base, m.t.base, false)
		}
	}
	s.images = images
	m.placements = next
	m.frame = s.String()
	lines := strings.Split(m.frame, "\n")
	var changed []int
	for y, l := range lines {
		if y >= len(m.lastLines) || m.lastLines[y] != l {
			changed = append(changed, y)
		}
	}
	m.lastLines = lines
	m.pictureSink(pics, changed)
}
