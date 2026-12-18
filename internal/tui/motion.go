package tui

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type effect struct{ kind, id string }
type transition struct {
	start    time.Time
	duration time.Duration
}

func (m *Model) startEffect(kind, id string, ms int) {
	if m.s.Motion {
		m.effects[effect{kind, id}] = transition{m.clock(), time.Duration(ms) * time.Millisecond}
	}
}
func (m *Model) progress(kind, id string) float64 {
	e, ok := m.effects[effect{kind, id}]
	if !ok || !m.s.Motion {
		return 1
	}
	p := max(0., min(1., float64(m.now.Sub(e.start))/float64(e.duration)))
	return p * (2 - p)
}
func (m *Model) pruneEffects() {
	for k, e := range m.effects {
		if !m.s.Motion || m.now.Sub(e.start) >= e.duration || k.kind == "panel" && m.popup.kind == "" {
			delete(m.effects, k)
		}
	}
}
func (m *Model) looping() bool {
	if !m.s.Motion || m.popup.kind == "info" && m.l.chat.w == 0 {
		return false
	}
	for i, end := m.first, m.listEnd(); i < end; i++ {
		c := m.filtered[i]
		if m.presence[c.JID].typing != "" || c.LastFromMe && c.LastTick == wacli.TickPending {
			return true
		}
	}
	if m.l.chat.w == 0 || m.photo != "" || m.popup.kind == "info" {
		return false
	}
	if m.presence[m.chat.JID].typing != "" {
		return true
	}
	for i := m.firstVisible(); i < len(m.blocks) && m.visible(m.blocks[i]); i++ {
		if m.messages[i].Tick == wacli.TickPending {
			return true
		}
	}
	return false
}
func (m *Model) phase(n int) int {
	if !m.s.Motion {
		return 0
	}
	return int(m.now.UnixMilli()/75%int64(n)+int64(n)) % n
}
func (m *Model) typingLabel(s string, available int) string {
	if m.s.Motion {
		s = strings.TrimSuffix(s, "…") + " " + [...]string{"⠂⠄⠄", "⠄⠂⠄", "⠄⠄⠂"}[m.phase(3)]
	}
	if width(s) > available {
		at := max(strings.LastIndex(s, strings.TrimSuffix(i18n.T("ui.typing"), "…")), strings.LastIndex(s, strings.TrimSuffix(i18n.T("ui.recording"), "…")))
		if at > 0 {
			prefix := cut(strings.TrimSpace(s[:at]), available-width(s[at:])-1)
			if prefix != "" {
				prefix += " "
			}
			s = prefix + s[at:]
		}
	}
	return cut(s, available)
}
func (m *Model) tickStyle(tick wacli.Tick, kind, id, bg string) (string, string) {
	label, fg := m.t.tick(tick)
	switch tick {
	case wacli.TickPending:
		label = [...]string{"◷", "◶", "◵", "◴"}[m.phase(4)]
	case wacli.TickSent, wacli.TickDelivered:
		fg = blend(bg, fg, m.progress(kind, id))
	case wacli.TickRead:
		fg = blend(m.t.muted, fg, m.progress(kind, id))
	}
	return label, fg
}
func (m *Model) changeEffects(a, b wacli.Message) {
	if !m.s.Motion {
		return
	}
	if a.Tick != b.Tick && b.Tick >= wacli.TickSent {
		m.startEffect("tick", b.ID, 300)
	}
	if len(b.Reactions) == 0 {
		return
	}
	counts := map[string]int{}
	for _, r := range a.Reactions {
		counts[reactionEmoji(r.Emoji)]++
	}
	for _, r := range b.Reactions {
		emoji := reactionEmoji(r.Emoji)
		counts[emoji]--
		if counts[emoji] < 0 {
			m.startEffect("chip:"+emoji, b.ID, 220)
		}
	}
}
func (m *Model) transferSend(local string, prior wacli.Tick, v wacli.Message) {
	for _, kind := range []string{"send", "tick"} {
		key := effect{kind, local}
		if e, ok := m.effects[key]; ok {
			m.effects[effect{kind, v.ID}] = e
			delete(m.effects, key)
		}
	}
	if v.Tick >= wacli.TickSent && prior != v.Tick {
		m.startEffect("tick", v.ID, 300)
	}
}
func (m *Model) tabEffects(old, next totals) {
	for i, n := range next {
		if n > old[i] {
			m.startEffect("tab", strconv.Itoa(i), 240)
		}
		if next.rest(i) > old.rest(i) {
			m.startEffect("moreTabs", strconv.Itoa(i), 240)
		}
	}
}
func (m *Model) pulse(kind, id string) string {
	return blend(m.t.text, m.t.green, m.progress(kind, id))
}
func (m *Model) panelShift() int {
	if m.progress("panel", "") < .5 {
		return 1
	}
	return 0
}
func (m *Model) bubbleShift(i int) int {
	v := m.messages[i]
	if !v.FromMe {
		if m.progress("incoming", v.ID) < .5 {
			return 1
		}
		return 0
	}
	if !m.follow || m.input != "" || m.focus != box || i != len(m.messages)-1 {
		return 0
	}
	p := m.progress("send", v.ID)
	if p >= 1 {
		return 0
	}
	b := m.blocks[i]
	distance := m.l.box.y - (m.l.view.y + b.top - m.offset + b.b.topPad())
	return int(math.Round(float64(distance) * math.Round((1-p)*3) / 3))
}
