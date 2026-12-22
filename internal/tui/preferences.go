package tui

import (
	"context"
	"slices"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func motionChoice(level settings.MotionLevel) (string, settings.MotionLevel) {
	switch level {
	case settings.MotionOff:
		return i18n.T("ui.off"), settings.MotionLow
	case settings.MotionLow:
		return i18n.T("ui.motion.low"), settings.MotionMedium
	case settings.MotionHigh:
		return i18n.T("ui.motion.high"), settings.MotionOff
	default:
		return i18n.T("ui.motion.medium"), settings.MotionHigh
	}
}

func (m *Model) settingsPanel(at int) {
	p := panel{kind: "settings", title: i18n.T("ui.settings"), pos: at}
	toggle := func(label, desc string, setting *bool) {
		i := len(p.items)
		value := i18n.T("ui.off")
		if *setting {
			value = i18n.T("ui.on")
		}
		p.items = append(p.items, item{label: i18n.T(label), desc: i18n.T(desc), right: value, run: func(m *Model) {
			if setting == &m.s.TypingStatus && m.s.TypingStatus {
				m.eachPane(m.endTyping)
			}
			*setting = !*setting
			if setting == &m.s.ShowDetails {
				m.eachPane(func() { m.details = m.s.ShowDetails })
			}
			m.save()
			m.settingsPanel(i)
		}})
	}
	toggle("ui.receipts", "ui.receiptsDesc", &m.s.ReadReceipts)
	toggle("ui.typingStatus", "ui.typingDesc", &m.s.TypingStatus)
	toggle("ui.photos", "ui.photosDesc", &m.s.AutoPhotos)
	toggle("ui.autoVoice", "ui.voiceDesc", &m.s.AutoVoice)
	toggle("ui.showDetails", "ui.detailsDesc", &m.s.ShowDetails)
	toggle("ui.bell", "ui.bellDesc", &m.s.Bell)
	toggle("ui.avatars", "ui.avatarsDesc", &m.s.Avatars)
	motionRow := len(p.items)
	label, next := motionChoice(m.s.Motion)
	p.items = append(p.items, item{label: i18n.T("ui.motion"), desc: i18n.T("ui.motionDesc"), right: label, run: func(m *Model) {
		m.s.Motion = next
		m.save()
		m.settingsPanel(motionRow)
	}})
	toggle("ui.hints", "ui.hintsDesc", &m.s.ShowHints)
	toggle("ui.notify", "ui.notifyDesc", &m.s.Notify)
	toggle("ui.notifyPreview", "ui.previewDesc", &m.s.NotifyPreview)
	p.items = append(p.items, m.updateRow(len(p.items)))
	toggle("update.auto", "update.autoDesc", &m.s.CheckUpdates)
	if m.background != nil {
		p.items = append(p.items, m.backgroundRow(len(p.items)))
	}
	languageRow := len(p.items)
	p.items = append(p.items, item{label: i18n.T("ui.language"), right: m.languageName(), run: func(m *Model) {
		m.cycleLanguage(1)
		m.save()
		m.settingsPanel(languageRow)
	}})
	addTickColor := func(label string, tick wacli.Tick) {
		row := len(p.items)
		value := m.previewTickColor(tick)
		if value == "" {
			_, value = m.t.tick(tick)
		}
		p.items = append(p.items, item{label: i18n.T(label), desc: i18n.T("ui.tickColorDesc"), right: value, run: func(m *Model) {
			m.show(panel{kind: "color", title: i18n.T("ui.tickColorPrompt"), query: m.previewTickColor(tick), colorTick: tick, back: row})
		}})
	}
	addTickColor("ui.tickSent", wacli.TickSent)
	addTickColor("ui.tickDelivered", wacli.TickDelivered)
	addTickColor("ui.tickRead", wacli.TickRead)
	themeRow := len(p.items)
	p.items = append(p.items, item{label: i18n.T("ui.theme"), right: themeName(m.s.Theme), desc: i18n.T("ui.themeDesc"), run: func(m *Model) {
		m.s.Theme = nextTheme(m.s.Theme)
		m.t = palette(m.s.Theme)
		m.eachPane(func() { clear(m.cache) })
		m.save()
		m.settingsPanel(themeRow)
	}})
	dir := m.s.DownloadFolder
	if dir == "" {
		dir = "~/Downloads"
	}
	p.items = append(p.items, item{label: i18n.T("ui.folder"), desc: dir, right: i18n.T("ui.change"), run: func(m *Model) {
		m.show(panel{kind: "folder", title: i18n.T("ui.folderPrompt"), query: m.s.DownloadFolder})
	}})
	if at < 0 {
		p.pos = len(p.items) - 1
	}
	m.show(p)
}
func (m *Model) save() {
	if m.saving {
		m.saveAgain = true
		return
	}
	m.saving = true
	s := m.s
	m.run(func(ctx context.Context) change {
		m.saveMu.Lock()
		defer m.saveMu.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		err := settings.Save(s)
		return func(m *Model) {
			m.saving = false
			m.issue(err, i18n.T("ui.settingsFailed"))
			if m.saveAgain {
				m.saveAgain = false
				m.save()
			}
		}
	})
}

func (m *Model) languageName() string {
	switch m.s.Language {
	case "tr":
		return i18n.T("ui.tr")
	case "en":
		return i18n.T("ui.en")
	}
	return i18n.T("ui.system")
}

func (m *Model) cycleLanguage(dir int) {
	languages := []string{"", "tr", "en"}
	i := max(0, slices.Index(languages, m.s.Language))
	m.s.Language = languages[(i+dir+len(languages))%len(languages)]
	i18n.Set(m.s.Language)
	m.eachPane(func() { clear(m.cache) })
	clear(m.presence)
	clear(m.info)
	m.eachPane(func() { m.detailKey = ref{} })
	if m.ready {
		m.refresh()
		m.eachPane(func() {
			if m.chat.Kind == "group" {
				m.fetchInfo(false)
			}
		})
	}
	m.toast = ""
	m.lastLines = nil
	m.invalidate()
}
