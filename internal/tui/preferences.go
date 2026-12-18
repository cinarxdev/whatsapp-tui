package tui

import (
	"context"
	"slices"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
)

func (m *Model) settingsPanel(at int) {
	p := panel{kind: "settings", title: i18n.T("ui.settings"), pos: at}
	choices := []struct {
		label, desc string
		value       *bool
	}{
		{i18n.T("ui.receipts"), i18n.T("ui.receiptsDesc"), &m.s.ReadReceipts},
		{i18n.T("ui.typingStatus"), i18n.T("ui.typingDesc"), &m.s.TypingStatus},
		{i18n.T("ui.photos"), i18n.T("ui.photosDesc"), &m.s.AutoPhotos},
		{i18n.T("ui.autoVoice"), i18n.T("ui.voiceDesc"), &m.s.AutoVoice},
		{i18n.T("ui.showDetails"), i18n.T("ui.detailsDesc"), &m.s.ShowDetails},
		{i18n.T("ui.bell"), i18n.T("ui.bellDesc"), &m.s.Bell},
		{i18n.T("ui.avatars"), i18n.T("ui.avatarsDesc"), &m.s.Avatars},
		{i18n.T("ui.motion"), i18n.T("ui.motionDesc"), &m.s.Motion},
		{i18n.T("ui.hints"), i18n.T("ui.hintsDesc"), &m.s.ShowHints},
		{i18n.T("ui.notify"), i18n.T("ui.notifyDesc"), &m.s.Notify},
		{i18n.T("ui.notifyPreview"), i18n.T("ui.previewDesc"), &m.s.NotifyPreview},
	}
	for i, c := range choices {
		value := i18n.T("ui.off")
		if *c.value {
			value = i18n.T("ui.on")
		}
		p.items = append(p.items, item{label: c.label, desc: c.desc, right: value, run: func(m *Model) {
			if c.value == &m.s.TypingStatus && m.s.TypingStatus {
				m.endTyping()
			}
			*c.value = !*c.value
			if c.value == &m.s.ShowDetails {
				m.details = m.s.ShowDetails
			}
			m.save()
			m.settingsPanel(i)
		}})
	}
	p.items = append(p.items, item{label: i18n.T("ui.language"), right: m.languageName(), run: func(m *Model) {
		m.cycleLanguage(1)
		m.save()
		m.settingsPanel(len(choices))
	}})
	p.items = append(p.items, item{label: i18n.T("ui.theme"), right: map[string]string{"acik": i18n.T("ui.light"), "gece": i18n.T("ui.night"), "koyu": i18n.T("ui.dark")}[m.s.Theme], desc: i18n.T("ui.themeDesc"), run: func(m *Model) {
		switch m.s.Theme {
		case "koyu":
			m.s.Theme = "gece"
		case "gece":
			m.s.Theme = "acik"
		default:
			m.s.Theme = "koyu"
		}
		m.t = palette(m.s.Theme)
		clear(m.cache)
		m.save()
		m.settingsPanel(len(choices) + 1)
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
	clear(m.cache)
	clear(m.presence)
	clear(m.info)
	m.detailKey = ref{}
	if m.ready {
		m.refresh()
		if m.chat.Kind == "group" {
			m.fetchInfo(false)
		}
	}
	m.toast = ""
	m.lastLines = nil
	m.invalidate()
}
