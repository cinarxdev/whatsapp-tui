package tui

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/update"
)

type updateState struct {
	version                           string
	demo, checking, failed, installed bool
	lastAttempt                       time.Time
	rel                               update.Release
	progress                          *atomic.Int64
	installMu                         sync.Mutex
	latest                            func(context.Context) (update.Release, error)
	install                           func(context.Context, update.Release, func(int64, int64)) error
}

func (m *Model) SetVersion(version string, demo bool) {
	m.updates.version = version
	m.updates.demo = demo
	m.updates.latest = update.Latest
	m.updates.install = update.Install
}

func (u *updateState) available() bool {
	return u.rel.Tag != "" && !u.demo && !u.installed && update.Newer(u.rel.Tag, u.version)
}

func (m *Model) updateHint() string {
	if m.updates.progress == nil && m.updates.available() {
		return i18n.T("update.hint", m.updates.rel.Tag)
	}
	return ""
}

func (u *updateState) status() string {
	switch {
	case u.demo:
		return i18n.T("update.demo")
	case u.installed:
		return i18n.T("update.installed", u.rel.Tag)
	case u.progress != nil:
		return i18n.T("update.progress", u.progress.Load())
	case u.checking:
		return i18n.T("update.checking")
	case u.failed:
		return i18n.T("update.checkFailed")
	case u.available():
		return i18n.T("update.available", u.rel.Tag)
	case u.rel.Tag != "":
		return i18n.T("update.latestRow", u.version)
	}
	if update.CheckVersion(u.version) != nil {
		return i18n.T("update.unavailable")
	}
	return i18n.T("update.check")
}

func (m *Model) updateRow(index int) item {
	u := &m.updates
	row := item{label: i18n.T("update.row"), right: u.status()}
	if u.demo || u.checking || u.progress != nil || u.installed {
		return row
	}
	row.run = func(m *Model) {
		if err := update.CheckVersion(u.version); err != nil {
			m.notify(err.Error(), true)
		} else if u.available() {
			m.installUpdate()
		} else {
			m.checkUpdates(false)
		}
		m.settingsPanel(index)
	}
	return row
}

func (m *Model) refreshUpdates() {
	if m.popup.kind == "settings" {
		m.settingsPanel(m.popup.pos)
	}
}

func (m *Model) maybeCheckUpdates() {
	if m.hinted && !m.updates.lastAttempt.IsZero() && m.clock().Sub(m.updates.lastAttempt) >= 3*time.Hour {
		m.checkUpdates(true)
	}
}

func (m *Model) checkUpdates(startup bool) {
	u := &m.updates
	if u.demo || startup && !m.s.CheckUpdates || update.CheckVersion(u.version) != nil || u.checking || u.progress != nil || u.installed {
		return
	}
	u.checking = true
	u.lastAttempt = m.clock()
	version, latest := u.version, u.latest
	m.run(func(ctx context.Context) change {
		check := settings.LastUpdateCheck()
		age := time.Since(check.Checked)
		if !startup || age < 0 || age >= time.Hour {
			check.Checked, check.Failed = time.Now(), true
			if err := check.Save(); err == nil || !startup {
				rel, err := latest(update.WithVersion(ctx, version))
				if err == nil {
					check.Tag, check.Failed = rel.Tag, false
					_ = check.Save()
				}
			}
		}
		fresh := ""
		if !check.Failed && update.Newer(check.Tag, version) && check.Notified != check.Tag {
			check.Notified = check.Tag
			_ = check.Save()
			fresh = check.Tag
		}
		return func(m *Model) {
			u := &m.updates
			u.checking = false
			u.rel = update.Release{}
			if !check.Failed {
				u.rel = update.FromTag(check.Tag)
			}
			u.failed = u.rel.Tag == ""
			if fresh != "" && u.available() {
				m.notify(i18n.T("update.toast", fresh), false)
			}
			m.refreshUpdates()
		}
	})
}

func (m *Model) installUpdate() {
	u := &m.updates
	if !u.available() || u.progress != nil {
		return
	}
	progress := new(atomic.Int64)
	u.progress = progress
	version, rel, install := u.version, u.rel, u.install
	m.queue(m.task(4*time.Minute, func(ctx context.Context) change {
		u.installMu.Lock()
		defer u.installMu.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		err := install(update.WithVersion(ctx, version), rel, func(done, total int64) {
			if total > 0 {
				progress.Store(done * 100 / total)
			}
		})
		return func(m *Model) {
			m.updates.progress = nil
			m.updates.installed = err == nil
			if err != nil {
				m.notify(fmt.Errorf(i18n.T("update.failed"), err).Error(), true)
			} else if m.popup.kind != "settings" {
				m.notify(m.updates.status(), false)
			}
			m.refreshUpdates()
		}
	}))
	m.watchProgress(progress)
}

func (m *Model) watchProgress(progress *atomic.Int64) {
	m.after(100*time.Millisecond, func(m *Model) {
		if m.updates.progress == progress {
			m.refreshUpdates()
			m.watchProgress(progress)
		}
	})
}
