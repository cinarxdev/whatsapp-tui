package tui

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/cinarxdev/whatsapp-tui/internal/console"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type pictureTrace struct {
	out         *console.Output
	lines       []string
	pics, shown []Picture
	counts      map[Picture]int
}

func tracePictures(t *testing.T, m *Model) *pictureTrace {
	f, err := os.CreateTemp(t.TempDir(), "screen")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	r := &pictureTrace{out: console.NewOutput(f), counts: make(map[Picture]int)}
	m.SetPictureSink(func(pics []Picture, changed []int) {
		r.pics = pics
		r.out.Frame(pics, changed)
	})
	return r
}

func writtenCells(body string, w, h int) []bool {
	cells := make([]bool, w*h)
	parser := ansi.NewParser()
	for y, line := range strings.Split(body, "\n") {
		x := 0
		for len(line) > 0 {
			seq, width, n, _ := ansi.DecodeSequence(line, 0, parser)
			line = line[n:]
			paint := width
			if strings.HasPrefix(seq, "\x1b[") {
				switch parser.Command() {
				case 'G':
					col, _ := parser.Param(0, 1)
					x = col - 1
				case 'X':
					paint, _ = parser.Param(0, 1)
				}
			}
			for i := x; i < min(w, x+paint); i++ {
				cells[y*w+i] = true
			}
			x += width
		}
	}
	return cells
}

func (r *pictureTrace) flush(t *testing.T, m *Model) {
	t.Helper()
	checkFrame(t, m)
	lines := strings.Split(m.View(), "\n")
	var buf strings.Builder
	buf.WriteString(ansi.CursorHomePosition)
	changed := false
	for y, line := range lines {
		if y >= len(r.lines) || r.lines[y] != line {
			changed = true
			buf.WriteString(ansi.Truncate(line, m.w, ""))
			if y+1 < len(lines) {
				buf.WriteByte('\r')
			}
		}
		if y+1 < len(lines) {
			buf.WriteByte('\n')
		}
	}
	r.lines = lines
	var data string
	if changed {
		buf.WriteString(ansi.CursorPosition(0, m.h))
		pos, err := r.out.Seek(0, io.SeekCurrent)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.out.Write([]byte(buf.String())); err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(io.NewSectionReader(r.out, pos, 1<<30))
		if err != nil {
			t.Fatal(err)
		}
		data = string(raw)
	}
	body, _, _ := strings.Cut(data, "\x1b7")
	if strings.Contains(body, "\x1b]watui;") {
		t.Fatal("picture marker reached the terminal")
	}
	written := writtenCells(body, m.w, m.h)
	checkCells := func(p Picture, want bool) {
		for y := p.Y; y < min(m.h, p.Y+p.Rows); y++ {
			for x := p.X; x < min(m.w, p.X+p.Cols); x++ {
				if written[y*m.w+x] != want {
					t.Fatalf("picture at %d,%d: text write to cell %d,%d = %t, want %t", p.X, p.Y, x, y, !want, want)
				}
			}
		}
	}
	draws := strings.Count(data, "\x1bP")
	for _, p := range r.pics {
		n := strings.Count(data, fmt.Sprintf("\x1b[%d;%dH", p.Y+1, p.X+1)+p.Sixel)
		draws -= n
		r.counts[p] += n
		if n > 0 && p.X >= m.l.chat.x && p.Y >= m.l.view.y && (m.progress("scroll", "") < 1 || m.progress("open", "") < 1) {
			t.Errorf("picture drawn while moving at %d,%d", p.X, p.Y)
		}
		if n > 0 && p.X >= m.l.chat.x && m.popup.kind == "info" && m.panelOpacity() < 1 {
			t.Errorf("picture drawn while profile was fading at %d,%d", p.X, p.Y)
		}
		if n == 0 {
			if !slices.Contains(r.shown, p) {
				t.Errorf("missing draw at %d,%d", p.X, p.Y)
			}
			checkCells(p, false)
		}
	}
	if draws != 0 {
		t.Errorf("%d unaccounted DCS sequences", draws)
	}
	for _, p := range r.shown {
		if !slices.Contains(r.pics, p) {
			checkCells(p, true)
		}
	}
	r.shown = r.pics
}

func TestSixelTransitions(t *testing.T) {
	m := profileDemo(t, "en")
	if !media.SixelEnabled() {
		t.Cleanup(media.DisableSixel)
	}
	m.s.Avatars = true
	m.chat = m.chats[1]
	m.filtered = nil
	m.filter(false)
	m.loadMessages()
	_, cmd := m.Update(console.Capabilities{Sixel: true})
	execute(m, cmd)
	r := tracePictures(t, m)
	start := time.Now()
	m.clock = func() time.Time { return start.Add(time.Duration(m.spin) * 33 * time.Millisecond) }
	m.s.Motion = settings.MotionHigh
	m.Update(change(nil))
	r.flush(t, m)
	if len(r.pics) < 3 {
		t.Fatal("missing demo avatars")
	}
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				run(c)
			}
			return
		}
		_, more := m.Update(msg)
		if m.spin > 120 {
			t.Fatal("animation never settled", m.effects)
		}
		r.flush(t, m)
		run(more)
	}
	transition := func(name string, cmd tea.Cmd) {
		clear(r.counts)
		if !m.ticking {
			t.Fatal(name, "animation did not start")
		}
		r.flush(t, m)
		run(cmd)
		if m.ticking {
			t.Fatal(name, "still ticking", m.effects)
		}
		total := 0
		var counts []string
		for p, n := range r.counts {
			total += n
			counts = append(counts, fmt.Sprintf("(%d,%d)=%d", p.X, p.Y, n))
			if n > 1 || n > 0 && !slices.Contains(r.pics, p) {
				t.Errorf("%s drew picture at %d,%d %d times, final=%v", name, p.X, p.Y, n, slices.Contains(r.pics, p))
			}
		}
		slices.Sort(counts)
		t.Logf("%s: %d draws %s", name, total, strings.Join(counts, " "))
	}
	_, cmd = m.Update(change(func(m *Model) { m.choose(m.chats[0], true) }))
	transition("switch", cmd)
	if !slices.ContainsFunc(r.pics, func(p Picture) bool { return p.X > m.l.side.w && p.Y >= m.l.view.y }) {
		t.Fatal("missing group portraits")
	}
	cmd = click(m, m.l.chat.x+2, 1)
	reserved := m.profilePictureRect()
	transition("open", cmd)
	big := m.profilePictureRect()
	if big != reserved || big.h < 4 || !slices.ContainsFunc(r.pics, func(p Picture) bool { return p.X == big.x && p.Y == big.y && p.Rows == big.h && r.counts[p] == 1 }) {
		t.Fatal("expected one full portrait in reserved space", reserved, big)
	}
	transition("close", press(m, tea.KeyEsc))
	m.scroll(-32)
	_, cmd = m.Update(change(nil))
	run(cmd)
	r.flush(t, m)
	transition("scroll", press(m, tea.KeyEnd))
	transition("help", press(m, tea.KeyF1))
	transition("dismiss", press(m, tea.KeyEsc))
	full := pictureID{m.chat.JID, true}
	saved := m.pictures[full]
	m.pictures[full] = &portrait{busy: true}
	transition("uncached profile", click(m, m.l.chat.x+2, 1))
	titleY := m.popup.page.rows[0].y
	clear(r.counts)
	for _, pic := range []*portrait{{fails: 1, retry: time.Now().Add(time.Hour)}, {busy: true}, saved} {
		m.pictures[full] = pic
		m.Update(change(nil))
		r.flush(t, m)
		if m.profilePictureRect() != big || m.popup.page.rows[0].y != titleY {
			t.Fatal("profile moved during download or retry")
		}
	}
	if !slices.ContainsFunc(r.pics, func(p Picture) bool { return p.Sixel == saved.frame.Sixel && r.counts[p] == 1 }) {
		t.Fatal("late picture did not render")
	}
	transition("dismiss profile", press(m, tea.KeyEsc))
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
		resize(m, size[0], size[1])
		r.flush(t, m)
		for _, level := range []settings.MotionLevel{settings.MotionOff, settings.MotionLow, settings.MotionMedium, settings.MotionHigh} {
			m.s.Motion = level
			m.startEffect("bar", "", 160)
			m.startEffect("open", "", 180)
			_, cmd = m.Update(change(nil))
			r.flush(t, m)
			run(cmd)
			if m.ticking {
				t.Fatal("idle ticker", level, size)
			}
		}
	}
}

func TestSixelMoveOverIdenticalText(t *testing.T) {
	m := &Model{pane: newPane(false), w: 40, h: 10, t: palette("")}
	r := tracePictures(t, m)
	for n, x := range []int{4, 18, 18, -1} {
		m.canvas = newScreen(m.w, m.h, m.t.base)
		if x >= 0 {
			pixels := "\x1bPq?\x1b\\"
			if n == 2 {
				pixels = "\x1bPq@\x1b\\"
			}
			m.canvas.image(rect{x, 2, 4, 2}, m.canvas.rect, pixels)
		}
		m.canvas.image(rect{26, 2, 4, 2}, m.canvas.rect, "\x1bPqA\x1b\\")
		m.publishPictures()
		r.flush(t, m)
	}
}

func TestSixelSplitPanes(t *testing.T) {
	m := splitDemo(t, "en")
	if !media.SixelEnabled() {
		t.Cleanup(media.DisableSixel)
	}
	m.s.Avatars = true
	_, cmd := m.Update(console.Capabilities{Sixel: true})
	execute(m, cmd)
	r := tracePictures(t, m)
	advance := controlledClock(m)
	m.s.Motion = settings.MotionHigh
	m.Update(change(nil))
	r.flush(t, m)
	transition := func(name string, cmd tea.Cmd, focus bool) {
		t.Helper()
		clear(r.counts)
		prior := slices.Clone(r.pics)
		r.flush(t, m)
		var run func(tea.Cmd)
		run = func(c tea.Cmd) {
			if c == nil {
				return
			}
			msg := c()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, job := range batch {
					run(job)
				}
				return
			}
			_, next := m.Update(msg)
			r.flush(t, m)
			if m.spin > 90 {
				t.Fatal("animation never settled")
			}
			advance(33)
			r.flush(t, m)
			run(next)
		}
		run(cmd)
		if m.ticking {
			t.Fatal(name, "idle ticker")
		}
		for p, n := range r.counts {
			if n > 1 || n > 0 && (focus || slices.Contains(prior, p) || !slices.Contains(r.pics, p)) {
				t.Fatal(name, "unexpected draw", p.X, p.Y, n)
			}
		}
		if focus && !slices.Equal(prior, r.pics) {
			t.Fatal("placements changed on focus")
		}
		for _, p := range m.panes {
			if !slices.ContainsFunc(r.pics, func(pic Picture) bool { return pic.X == p.l.chat.x+2 && pic.Y == 0 }) {
				t.Fatal(name, "missing header picture", p.chat.Name)
			}
		}
	}
	transition("open second", splitChat(m, m.filtered[1]), false)
	third := slices.IndexFunc(m.filtered, func(c wacli.Chat) bool {
		pic := m.pictures[pictureID{c.JID, false}]
		return m.paneIndex(c.JID) < 0 && pic != nil && pic.frame.Sixel != ""
	})
	if third < 0 {
		t.Fatal("missing demo portrait")
	}
	transition("open third", splitChat(m, m.filtered[third]), false)
	transition("previous", paneAlt(m, tea.KeyLeft), true)
	transition("jump", paneAlt(m, tea.KeyRunes, '1'), true)
	transition("click", click(m, m.panes[2].l.box.x+3, m.l.box.y), true)
	transition("close third", press(m, tea.KeyCtrlW), false)
	transition("close second", press(m, tea.KeyCtrlW), false)
}
