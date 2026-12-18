package tui

import (
	"context"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/console"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type focus int

const (
	list focus = iota
	box
	selection
)

type status struct {
	typing, online string
	expires        time.Time
}
type flight struct{ busy, again bool }
type Model struct {
	pictureSink         func([]Picture, []int)
	placements          map[rect]Picture
	nextPicture         uint64
	lastLines           []string
	b                   wacli.Backend
	ctx                 context.Context
	cancel              context.CancelFunc
	s                   settings.Settings
	t                   theme
	w, h                int
	l                   layout
	canvas              *screen
	frame               string
	hover               target
	lastClick           hit
	clickTime           time.Time
	now                 time.Time
	clock               func() time.Time
	effects             map[effect]transition
	closing             panel
	closeOpacity        float64
	clearing            string
	previousTab         int
	previousRow         int
	unchanged           bool
	stored              []wacli.Message
	toast               string
	toastErr            bool
	toastSeq            int
	backfilling, hinted bool
	title               string

	ready, login, blur, opened  bool
	chatsLoaded                 bool
	desktop                     func(string, string) error
	notified                    map[string]time.Time
	syncCancel                  context.CancelFunc
	commands                    []tea.Cmd
	chatsFlight, messagesFlight flight
	debounce                    bool
	reading                     map[string]bool
	needRead                    bool
	presence                    map[string]status
	info                        map[string]wacli.ChatInfo
	typingTo                    string
	typingAt                    time.Time
	saving, saveAgain           bool
	saveMu                      sync.Mutex
	updates                     updateState

	focus           focus
	chats, filtered []wacli.Chat
	chat            wacli.Chat
	tab, first      int
	query           string
	searchFocus     bool
	history
	details      bool
	detail       wacli.Detail
	detailKey    ref
	detailOffset int
	draft
	disk        *draftStore
	drafts      map[string]draft
	pending     map[string][]*outgoing
	sending     map[string]bool
	claimed     map[string]bool
	serial      int
	matches     completionList
	loadingInfo map[string]bool
	recent      []string
	popup       panel
	playback
	avatars
	ticking      bool
	tickInterval time.Duration
	tickSeq      int
	spin         int
}

type Picture = console.Picture

func (m *Model) SetPictureSink(fn func([]Picture, []int)) { m.pictureSink = fn }

func New(b wacli.Backend, s settings.Settings) *Model {
	i18n.Set(s.Language)
	ctx, cancel := context.WithCancel(context.Background())
	m := &Model{clock: time.Now, effects: make(map[effect]transition), b: b, s: s, t: palette(s.Theme), ctx: ctx, cancel: cancel,
		presence: make(map[string]status), info: make(map[string]wacli.ChatInfo), reading: make(map[string]bool),
		pending: make(map[string][]*outgoing), sending: make(map[string]bool), claimed: make(map[string]bool), drafts: make(map[string]draft),
		details: s.ShowDetails}
	m.loadingInfo = make(map[string]bool)
	m.resetHistory()
	m.desktop = media.Notify
	m.notified = make(map[string]time.Time)
	m.initMedia()
	m.pictures = make(map[pictureID]*portrait)
	return m
}
func (m *Model) Cleanup() {
	m.cancel()
	m.updates.installMu.Lock()
	m.updates.installMu.Unlock()
	m.closeMedia()
	if m.disk != nil {
		m.trackDraft()
		m.disk.close()
	}
	if m.saving || m.popup.kind == "welcome" {
		m.saveMu.Lock()
		_ = settings.Save(m.s)
		m.saveMu.Unlock()
	}
}

type change func(*Model)
type job func(context.Context) change

func (m *Model) task(d time.Duration, work job) tea.Cmd {
	parent := m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, d)
		defer cancel()
		return work(ctx)
	}
}
func (m *Model) queue(cmd tea.Cmd) {
	if cmd != nil {
		m.commands = append(m.commands, cmd)
	}
}
func (m *Model) run(work job) { m.queue(m.task(25*time.Second, work)) }
func (m *Model) after(d time.Duration, fn change) {
	m.queue(tea.Tick(d, func(time.Time) tea.Msg { return fn }))
}
func (m *Model) notify(s string, bad bool) {
	m.toast, m.toastErr = single(s), bad
	delete(m.effects, effect{"toastOut", ""})
	if m.ready {
		m.startEffect("toastIn", "", 140)
	}
	m.toastSeq++
	n := m.toastSeq
	d := 3 * time.Second
	if bad {
		d *= 2
	}
	m.after(d, func(m *Model) { m.expireToast(n) })
}
func (m *Model) expireToast(seq int) {
	if m.toastSeq != seq || m.toast == "" {
		m.unchanged = true
		return
	}
	if m.ready && m.enabled("toastOut") {
		m.startEffect("toastOut", "", 160)
	} else {
		m.toast = ""
	}
}
func (m *Model) notice() string {
	if m.backfilling {
		return m.spinner() + " " + i18n.T("ui.historyLoading")
	}
	return m.toast
}
func (m *Model) issue(err error, what string) bool {
	if err == nil {
		return false
	}
	m.notify(i18n.T("ui.error", what, err.Error()), true)
	return true
}
func (m *Model) invalidate() { m.canvas = nil }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	oldFiles, oldEdit := len(m.files), m.edit.ID
	oldText, oldCursor, oldFocus, oldChat := m.input, m.cursor, m.focus, m.chat.JID
	previousPanel, oldTab, oldSelected := m.popup, m.tab, m.selected
	m.unchanged = false
	switch v := msg.(type) {
	case change:
		if v != nil {
			v(m)
		}
	case console.Capabilities:
		if v.Sixel && !media.SixelEnabled() {
			media.EnableSixel()
			m.redrawPictures()
		}
	case tea.WindowSizeMsg:
		m.w, m.h = max(0, v.Width), max(0, v.Height)
		m.lastLines = nil
		m.placements = nil
	case tea.BlurMsg:
		m.blur = true
		m.endTyping()
	case tea.FocusMsg:
		m.blur = false
		m.markRead()
	case tea.KeyMsg:
		if v.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		if m.login && v.Type == tea.KeyEnter {
			m.authenticate()
		} else if m.ready {
			m.key(v)
		}
	case tea.MouseMsg:
		if !m.ready || !m.mouse(v) {
			return m, nil
		}
	case wacli.SyncEvent:
		m.event(v)
	default:
		return m, nil
	}
	if oldChat == m.chat.JID && oldText != m.input {
		if m.input != "" && m.clearing != "" {
			m.clearing = ""
			delete(m.effects, effect{"composer", ""})
		}
		m.trackDraft()
	}
	if oldFiles != len(m.files) || oldEdit != m.edit.ID || m.input != oldText || m.cursor != oldCursor || oldFocus != m.focus || oldChat != m.chat.JID {
		m.updateCompletions()
	}
	if !m.unchanged && m.ready && m.w > 0 && m.h > 0 {
		m.now = m.clock()
		if previousPanel.kind != m.popup.kind || m.popup.kind == "info" && previousPanel.scope != m.popup.scope {
			m.panelTransition(previousPanel)
		}
		if oldTab != m.tab {
			m.previousTab = oldTab
			m.startEffect("tabs", "", 180)
		}
		m.pruneEffects()
		m.reflow()
		if oldChat == m.chat.JID && oldSelected != m.selected {
			if oldSelected != "" {
				m.startEffect("deselect", oldSelected, 150)
			}
			if m.selected != "" {
				m.startEffect("select", m.selected, 150)
			}
		}
		if m.popup.kind == "info" {
			m.prepareProfile()
		} else {
			m.visibleMedia()
		}
		m.visibleAvatars()
		m.animate()
	}
	if !m.unchanged {
		m.invalidate()
	}
	cmds := m.commands
	m.commands = nil
	return m, tea.Batch(cmds...)
}
