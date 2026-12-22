package tui

import (
	"context"
	"math"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/background"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const catchupMin = 20

type catchup struct {
	total, base, synced int
	started, last       time.Time
	settling            bool
}

func (c catchup) quiet() bool { return c.total >= catchupMin || c.settling }

func (c catchup) done() int { return min(max(0, c.synced-c.base), c.total) }

func (m *Model) backlog(e wacli.SyncEvent) {
	c := &m.catchup
	now := m.clock()
	switch {
	case !e.Active:
		total := c.total
		m.catchup = catchup{synced: c.synced, settling: total >= catchupMin}
		if total >= catchupMin {
			m.notify(i18n.T("catchup.done", total), false)
			m.refresh()
		}
	case e.Done > 0:
		c.synced, c.last = e.Done, now
	default:
		*c = catchup{total: e.Total, base: c.synced, synced: c.synced, started: now, last: now}
	}
}

func (m *Model) refreshDelay() time.Duration {
	if m.catchup.total >= catchupMin {
		return 1500 * time.Millisecond
	}
	return 150 * time.Millisecond
}

func (m *Model) catchupLine() string {
	c, now := m.catchup, m.clock()
	if c.total < catchupMin || now.Sub(c.last) > time.Minute {
		return ""
	}
	done := c.done()
	line := i18n.T("catchup.count", done, c.total)
	spent := now.Sub(c.started)
	if done == 0 || spent < 5*time.Second {
		return line
	}
	left := spent.Seconds() / float64(done) * float64(c.total-done)
	if left < 60 {
		return line + i18n.T("catchup.soon")
	}
	return line + i18n.T("catchup.minutes", int(math.Ceil(left/60)))
}

func (m *Model) SetBackground(apply func(bool) error) {
	m.background = apply
	if m.s.BackgroundSync {
		m.applyBackground(true, false)
	}
}

func (m *Model) applyBackground(on, tell bool) {
	apply := m.background
	m.run(func(context.Context) change {
		err := apply(on)
		return func(m *Model) {
			if err != nil {
				if tell {
					m.s.BackgroundSync = !on
					m.save()
					if m.popup.kind == "settings" {
						m.settingsPanel(m.popup.pos)
					}
				}
				m.issue(err, i18n.T("background.failed"))
			} else if tell && on {
				m.notify(i18n.T("background.on"), false)
			}
		}
	})
}

func (m *Model) backgroundRow(index int) item {
	value := i18n.T("ui.off")
	if m.s.BackgroundSync {
		value = i18n.T("ui.on")
	}
	return item{label: i18n.T("background.row"), desc: i18n.T("background.desc", background.Minutes), right: value, run: func(m *Model) {
		m.s.BackgroundSync = !m.s.BackgroundSync
		m.save()
		m.applyBackground(m.s.BackgroundSync, true)
		m.settingsPanel(index)
	}}
}
