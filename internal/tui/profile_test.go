package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/demo"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const demoDeniz = "905550000001@s.whatsapp.net"

func profileDemo(t *testing.T, lang string) *Model {
	t.Helper()
	isolateConfig(t)
	old := i18n.Lang()
	t.Cleanup(func() { i18n.Set(old) })
	i18n.Set(lang)
	b, err := demo.New()
	if err != nil {
		t.Fatal(err)
	}
	s := settings.Default()
	s.Language, s.Motion, s.AutoPhotos, s.Avatars = lang, settings.MotionOff, false, false
	m := New(b, s)
	t.Cleanup(m.Cleanup)
	m.ready, m.chatsLoaded = true, true
	m.chats, err = b.ListChats(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	m.filtered = m.chats
	m.chat = m.chats[0]
	m.setFocus(box)
	resize(m, 120, 36)
	return m
}

func showProfile(t *testing.T, m *Model, id string) {
	t.Helper()
	for _, c := range m.chats {
		if c.JID != id {
			continue
		}
		_, cmd := m.Update(change(func(m *Model) { m.openProfile(c.JID, c.Name, c.Kind) }))
		if !strings.Contains(checkFrame(t, m), i18n.T("ui.loading")) && m.info[id].JID == "" {
			t.Fatal("missing loading state")
		}
		execute(m, cmd)
		if m.popup.scope != id || m.ticking || strings.Contains(checkFrame(t, m), i18n.T("ui.loading")) {
			t.Fatal("profile did not settle", id)
		}
		return
	}
	t.Fatal("chat not found", id)
}

func TestProfilePages(t *testing.T) {
	for _, lang := range []string{"en", "tr"} {
		t.Run(lang, func(t *testing.T) {
			m := profileDemo(t, lang)
			m.presence[demoDeniz] = status{online: i18n.T("ui.online")}
			group := m.chat.JID
			for _, id := range []string{demoDeniz, group} {
				resize(m, 200, 60)
				showProfile(t, m, id)
				plain := checkFrame(t, m)
				want := []string{i18n.T("profile.media"), i18n.T("ui.starred"), i18n.T("ui.calls"), i18n.T("profile.details"), i18n.T("profile.lists"), "Deniz Aksoy"}
				if id == demoDeniz {
					want = append(want, "+90 555 000 00 01", i18n.T("ui.online"), i18n.T("profile.about"), i18n.T("profile.note"), i18n.T("profile.status"), i18n.T("profile.tags"), i18n.T("profile.saved"), "~Deniz", plural("profile.common", 2), "Aksoy Design", "deniz@example.com")
					for _, k := range m.popup.page.thumbs {
						if m.frames[k].Cols == 0 {
							t.Fatal("missing thumbnail", k)
						}
					}
					i := m.info[id]
					if len(m.popup.page.thumbs) == 0 || i.Media.Documents == 0 || i.Media.Links == 0 || i.Media.Audio == 0 || i.Calls != 2 || i.StatusCount != 2 {
						t.Fatalf("incomplete demo %+v", i)
					}
				} else {
					want = append(want, i18n.T("profile.members", 5), i18n.T("profile.creator"), i18n.T("profile.community"), i18n.T("profile.admin"), i18n.T("profile.role"), "●", i18n.T("profile.pinned"), m.info[id].Members[1].Label)
					if !m.info[id].Members[0].Self {
						t.Fatal("self not first")
					}
				}
				for _, label := range want {
					if label == "" || !strings.Contains(plain, label) {
						t.Fatal("missing", label)
					}
				}
				if strings.Contains(plain, "%!") || strings.Contains(plain, "profile.") {
					t.Fatal("bad translation")
				}
				m.s.Avatars = true
				for _, theme := range []string{"koyu", "gece", "acik", "dracula", "catppuccin", "tokyonight", "nord", "gruvbox"} {
					m.s.Theme, m.t = theme, palette(theme)
					for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
						resize(m, size[0], size[1])
						press(m, tea.KeyHome)
						checkFrame(t, m)
						press(m, tea.KeyPgDown)
						checkFrame(t, m)
						press(m, tea.KeyEnd)
						checkFrame(t, m)
					}
				}
				m.s.Avatars = false
				press(m, tea.KeyEsc)
			}
		})
	}
}

func profileSelect(t *testing.T, m *Model, action, id string) {
	t.Helper()
	press(m, tea.KeyHome)
	for j := 0; j < 24; j++ {
		r := m.popup.page.actions[m.popup.pos]
		if r.action == action && (id == "" || r.jid == id) {
			for _, h := range m.canvasHits() {
				if h.action == "profile" && h.index == m.popup.pos && h.id == action {
					return
				}
			}
			t.Fatal("selected row not visible", r, m.popup.scroll)
		}
		press(m, tea.KeyDown)
	}
	t.Fatal("not reachable", action, id)
}

func TestProfileNavigation(t *testing.T) {
	m := profileDemo(t, "en")
	group := m.chat.JID
	resize(m, 60, 18)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b"), Alt: true})
	execute(m, cmd)
	profileSelect(t, m, "member", demoDeniz)
	press(m, tea.KeyUp)
	if !m.info[group].Members[0].Self || m.popup.page.actions[m.popup.pos].jid != m.info[group].Members[0].JID {
		t.Fatal("member order")
	}
	press(m, tea.KeyDown)
	pos, scroll := m.popup.pos, m.popup.scroll
	for _, back := range []tea.KeyType{tea.KeyBackspace, tea.KeyEsc} {
		execute(m, press(m, tea.KeyEnter))
		if m.popup.scope != demoDeniz || m.chat.JID != group {
			t.Fatal("nested member")
		}
		press(m, back)
		if m.popup.scope != group || m.popup.pos != pos || m.popup.scroll != scroll {
			t.Fatal("group not restored")
		}
	}
	for _, h := range m.canvasHits() {
		if h.action == "profile" && h.index == pos {
			execute(m, click(m, h.x, h.y))
			break
		}
	}
	if m.popup.scope != demoDeniz {
		t.Fatal("click member")
	}
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, X: 20, Y: 10})
	if m.popup.scroll == 0 {
		t.Fatal("wheel did not scroll")
	}
	press(m, tea.KeyPgUp)
	if m.popup.scroll != 0 {
		t.Fatal("page up")
	}
	second := m.info[demoDeniz].CommonGroups[1]
	profileSelect(t, m, "group", second.JID)
	execute(m, press(m, tea.KeyEnter))
	if m.chat.JID != second.JID || m.popup.kind != "" || m.focus != box {
		t.Fatal("open common group")
	}
}

func TestProfileActionsAndEmptySections(t *testing.T) {
	m := profileDemo(t, "en")
	showProfile(t, m, demoDeniz)
	for _, key := range []string{"mute", "pin"} {
		profileSelect(t, m, key, "")
		execute(m, press(m, tea.KeyEnter))
		if !strings.Contains(checkFrame(t, m), i18n.T("ui.un"+key)) {
			t.Fatal("toggle", key)
		}
		execute(m, press(m, tea.KeyEnter))
	}
	profileSelect(t, m, "find", "")
	press(m, tea.KeyEnter)
	if m.popup.kind != "search" || m.popup.scope != demoDeniz {
		t.Fatal("search scope")
	}
	for _, action := range []string{"stars", "media"} {
		showProfile(t, m, demoDeniz)
		profileSelect(t, m, action, "")
		execute(m, press(m, tea.KeyEnter))
		if m.popup.scope != demoDeniz || len(m.popup.items) == 0 || m.popup.items[0].run == nil {
			t.Fatal("no results", action)
		}
		if action == "stars" && len(m.popup.items) != 1 {
			t.Fatal("wrong star scope")
		}
		execute(m, press(m, tea.KeyEnter))
		if m.chat.JID != demoDeniz || m.selected == "" || m.focus != selection {
			t.Fatal("jump", action)
		}
	}
	showProfile(t, m, demoDeniz)
	execute(m, press(m, tea.KeyEnter))
	if m.focus != box || m.popup.kind != "" {
		t.Fatal("message")
	}
	for _, c := range m.chats {
		if c.Kind != "channel" {
			continue
		}
		showProfile(t, m, c.JID)
		plain := checkFrame(t, m)
		for _, label := range []string{"About", "Media, links", "Starred messages", "Calls", "Status", "in common", "Members (", "Name they set", "0 messages", "0 members"} {
			if strings.Contains(plain, label) {
				t.Fatal("empty section", label)
			}
		}
	}
}

type delayedProfile struct{ wacli.Backend }

func (b delayedProfile) LocalChatInfo(ctx context.Context, jid, kind string) (wacli.ChatInfo, error) {
	info, err := b.ChatInfo(ctx, jid, kind)
	info.About = ""
	info.Calls = 0
	info.Media.Recent = nil
	return info, err
}

func (b delayedProfile) LiveChatInfo(_ context.Context, info wacli.ChatInfo) wacli.ChatInfo {
	info.About = "Available"
	return info
}

func TestProfileLateDetails(t *testing.T) {
	m := profileDemo(t, "en")
	m.b = delayedProfile{m.b}
	m.presence[demoDeniz] = status{online: i18n.T("ui.online")}
	resize(m, 200, 60)
	_, local := m.Update(change(func(m *Model) { m.openProfile(demoDeniz, "Deniz", "dm") }))
	_, live := m.Update(local())
	view := checkFrame(t, m)
	if !strings.Contains(view, "groups in common") || !strings.Contains(view, "Loading…") || strings.Contains(view, "Available") {
		t.Fatal(view)
	}
	profileSelect(t, m, "pin", "")
	execute(m, press(m, tea.KeyEnter))
	execute(m, live)
	view = checkFrame(t, m)
	if !strings.Contains(view, "Available") || !strings.Contains(view, "Unpin") || strings.Contains(view, "Loading…") || m.ticking {
		t.Fatal(view)
	}
	press(m, tea.KeyEsc)
	_, local = m.Update(change(func(m *Model) { m.openProfile(demoDeniz, "Deniz", "dm") }))
	_, live = m.Update(local())
	press(m, tea.KeyEsc)
	execute(m, live)
	if m.popup.kind != "" {
		t.Fatal("late reply reopened profile")
	}
}
