package tui

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type effect struct{ kind, id string }
type transition struct {
	start    time.Time
	duration time.Duration
}

func (m *Model) enabled(kind string) bool {
	switch m.s.Motion {
	case settings.MotionOff:
		return false
	case settings.MotionLow:
		switch kind {
		case "send", "composer", "tick", "preview", "typing":
			return true
		}
		return false
	case settings.MotionHigh:
		return true
	default:
		return kind != "scroll"
	}
}
func (m *Model) duration(ms int) time.Duration {
	d := time.Duration(ms) * time.Millisecond
	switch m.s.Motion {
	case settings.MotionLow:
		return d * 3 / 5
	case settings.MotionHigh:
		return d * 7 / 5
	default:
		return d
	}
}
func (m *Model) effectMap(kind string) map[effect]transition {
	switch kind {
	case "marker", "toastIn", "toastOut", "bar", "tabs", "row", "badge", "preview", "tab", "moreTabs":
		return m.globalEffects
	}
	return m.effects
}
func (m *Model) startEffect(kind, id string, ms int) {
	if m.enabled(kind) {
		m.effectMap(kind)[effect{kind, id}] = transition{m.clock(), m.duration(ms)}
	}
}
func (m *Model) progress(kind, id string) float64 {
	e, ok := m.effectMap(kind)[effect{kind, id}]
	if !ok || !m.enabled(kind) {
		return 1
	}
	p := max(0., min(1., float64(m.now.Sub(e.start))/float64(e.duration)))
	return p * (2 - p)
}
func (m *Model) pruneEffects() {
	m.prune(m.effects)
	if m.isActive() {
		m.prune(m.globalEffects)
	}
}
func (m *Model) prune(effects map[effect]transition) {
	for k, e := range effects {
		if !m.enabled(k.kind) || m.now.Sub(e.start) >= e.duration || k.kind == "panel" && m.popup.kind == "" {
			delete(effects, k)
			switch k.kind {
			case "close":
				m.closing = panel{}
			case "composer":
				m.clearing = ""
			case "toastOut":
				m.toast = ""
			}
		}
	}
}
func (m *Model) looping() bool {
	if !m.enabled("typing") || m.popup.kind == "info" && m.l.chat.w == 0 {
		return false
	}
	for i, end := m.first, m.listEnd(); i < end; i++ {
		c := m.filtered[i]
		if (m.presence[c.JID].typing != "" || c.LastFromMe && c.LastTick == wacli.TickPending) && m.previewDraft(c.JID) == "" {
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
	if !m.enabled("typing") {
		return 0
	}
	return int(m.now.UnixMilli()/75%int64(n)+int64(n)) % n
}
func (m *Model) typingLabel(s string, available int) string {
	if m.enabled("typing") {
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
func (m *Model) tickColorSetting(tick wacli.Tick) *string {
	switch tick {
	case wacli.TickSent:
		return &m.s.TickSentColor
	case wacli.TickDelivered:
		return &m.s.TickDeliveredColor
	case wacli.TickRead:
		return &m.s.TickReadColor
	}
	return nil
}
func (m *Model) previewTickColor(tick wacli.Tick) string {
	if field := m.tickColorSetting(tick); field != nil {
		color, _ := parseHexColor(*field)
		return color
	}
	return ""
}
func (m *Model) tickStyle(tick wacli.Tick, kind, id, bg string) (string, string) {
	label, fg := m.t.tick(tick)
	if kind == "preview" {
		if c := m.previewTickColor(tick); c != "" {
			fg = c
		}
	}
	switch tick {
	case wacli.TickPending:
		label = [...]string{"◷", "◶", "◵", "◴"}[m.phase(4)]
		fg = blend(bg, fg, m.progress("send", id))
	case wacli.TickSent, wacli.TickDelivered:
		fg = blend(bg, fg, m.progress(kind, id))
	case wacli.TickRead:
		fg = blend(m.t.muted, fg, m.progress(kind, id))
	}
	return label, fg
}
func (m *Model) changeEffects(a, b wacli.Message) {
	if !m.enabled("tick") {
		return
	}
	if a.Tick != b.Tick && b.Tick >= wacli.TickSent {
		m.startEffect("tick", b.ID, 300)
	}
	if len(b.Reactions) == 0 || !m.enabled("chip") {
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
func interpolate(from, to int, p float64) int {
	return from + int(math.Round(float64(to-from)*p))
}
func (m *Model) selectionStrength(id string) float64 {
	if id == m.flash {
		return 1
	}
	if id == m.selected {
		return m.progress("select", id)
	}
	return 1 - m.progress("deselect", id)
}
func (m *Model) noticeColor(bg string) string {
	fg := m.t.muted
	if m.toastErr {
		fg = m.t.red
	}
	if m.backfilling {
		return blend(bg, fg, m.progress("status", ""))
	}
	if m.toast == "" {
		return m.t.muted
	}
	return blend(bg, fg, m.progress("toastIn", "")*m.progress("toastOut", ""))
}
func (m *Model) panelTransition(previous panel) {
	if m.popup.kind != "" {
		m.closing = panel{}
		delete(m.effects, effect{"close", ""})
		m.startEffect("panel", "", 180)
	} else if m.enabled("close") {
		m.closeOpacity = m.progress("panel", "")
		if m.closeOpacity == 0 {
			return
		}
		m.closing = previous
		m.startEffect("close", "", 120)
	}
}
func (m *Model) panelOpacity() float64 {
	if m.closing.kind != "" {
		return m.closeOpacity * (1 - m.progress("close", ""))
	}
	return m.progress("panel", "")
}
func (m *Model) panelShift() int {
	if m.panelOpacity() < .5 {
		return 1
	}
	return 0
}
func (m *Model) bubbleShift(i int) int {
	rows, _ := m.bubblePosition(i)
	return rows
}
func (m *Model) bubblePosition(i int) (rows, eighths int) {
	v := m.messages[i]
	if m.progress("open", "") < .55 && m.progress("send", v.ID) == 1 {
		return 1, 0
	}
	if !v.FromMe {
		if m.progress("incoming", v.ID) < .5 {
			return 1, 0
		}
		return 0, 0
	}
	if !m.follow || m.input != "" || m.focus != box || i != len(m.messages)-1 {
		return 0, 0
	}
	p := m.progress("send", v.ID)
	if p >= 1 {
		return 0, 0
	}
	b := m.blocks[i]
	distance := m.l.box.y - (m.l.view.y + b.top - m.offset + b.b.topPad())
	offset := float64(distance) * (1 - p)
	rows = int(math.Round(offset))
	return rows, int(math.Round(8 * (offset - float64(rows))))
}
