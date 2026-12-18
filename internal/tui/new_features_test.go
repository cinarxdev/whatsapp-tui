package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("LC_ALL", "tr")
	i18n.Set("")
	os.Exit(m.Run())
}
func isolateConfig(t testing.TB) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(name, dir)
	}
	path, err := settings.Path()
	rel, relErr := filepath.Rel(dir, path)
	if err != nil || relErr != nil || !filepath.IsLocal(rel) {
		t.Fatal("test config outside temporary directory")
	}
}

func TestMarkupBoundaries(t *testing.T) {
	for _, literal := range []string{"2*3*4", "iş_birliği_", "x~sil~", "*space *", "* open*", "*no*tail", "*unclosed"} {
		got := parseSpans(literal, nil)
		if len(got) != 1 || got[0] != (span{text: literal}) {
			t.Errorf("%q: %+v", literal, got)
		}
	}
	got := parseSpans("*bold _literal_* _italic_ ~gone~ \x60*code*\x60 \x60\x60\x60one\ntwo\x60\x60\x60", nil)
	if len(got) != 9 || got[0].text != "bold _literal_" || !got[0].bold || got[0].italic || !got[2].italic || !got[4].strike || !got[6].code || got[6].text != "*code*" || !got[8].code || got[8].text != "one\ntwo" {
		t.Fatal(got)
	}
}

func TestRichWrapAndOSC(t *testing.T) {
	m, f := create(t, 1)
	url := "https://example.org/" + strings.Repeat("path_", 22) + "?k=1"
	v := &f.rows[0]
	v.Text = "> @Ada Kaya *hey*\n- _abc_ ~xyz~\n12. " + url + "."
	v.SenderJID = "sender"
	v.Mentions = []string{"Ada", "Ada Kaya"}
	m.accept(f.rows, page)
	resize(m, 80, 24)
	frame := checkFrame(t, m)
	if !strings.Contains(frame, "│ @Ada Kaya hey") || !strings.Contains(frame, "• abc xyz") || !strings.Contains(frame, "12. https://") {
		t.Fatal(frame)
	}
	var linked string
	found := false
	for _, row := range m.blocks[0].b.rows {
		if row.w > m.maxWidth() {
			t.Fatalf("overflow %d", row.w)
		}
		for _, p := range row.parts {
			if p.value == "@Ada Kaya" && p.bold && p.color == m.t.member("sender") {
				found = true
			}
			if p.url != "" {
				linked += p.value
				if p.url != url || p.x != 4 || p.color != m.t.blue {
					t.Fatal(p)
				}
			}
		}
	}
	if !found || linked != url {
		t.Fatal(linked, found)
	}
	open := "\x1b]8;;" + url + "\x1b\\"
	close := "\x1b]8;;\x1b\\"
	if n := strings.Count(m.View(), open); n < 2 || n != strings.Count(m.View(), close) {
		t.Fatal("unbalanced OSC", n)
	}
	for _, line := range strings.Split(m.View(), "\n") {
		if width(line) != 80 || width(ansi.Strip(line)) != 80 {
			t.Fatalf("width %d", width(line))
		}
	}
}

func TestEmojiAndPanel(t *testing.T) {
	m, _ := create(t, 3)
	press(m, tea.KeyEnter)
	if len(emojiCatalog) < 240 || len(emojiCatalog) > 280 {
		t.Fatal(len(emojiCatalog))
	}
	for _, q := range []string{":gul", ":kalp", ":smile", ":fire"} {
		m.setInput("")
		typeText(m, "a "+q)
		if len(m.matches.items) == 0 {
			t.Fatal(q)
		}
		icon := m.matches.items[0].value
		if q == ":fire" && icon != "🔥" || q == ":kalp" && icon != "❤️" {
			t.Fatal(icon)
		}
		press(m, tea.KeyTab)
		if m.input != "a "+icon {
			t.Fatal(m.input)
		}
	}
	typeText(m, " :f")
	if len(m.matches.items) != 0 {
		t.Fatal("early suggestions")
	}
	typeText(m, "i")
	press(m, tea.KeyEsc)
	if m.focus != box || len(m.matches.items) != 0 || !strings.HasSuffix(m.input, ":fi") {
		t.Fatal(m.input)
	}
	typeText(m, "re")
	press(m, tea.KeyEnter)
	if !strings.HasSuffix(m.input, "🔥") {
		t.Fatal(m.input)
	}
	press(m, tea.KeyCtrlE)
	if m.popup.items[0].label != "🔥" {
		t.Fatal("missing recent")
	}
	press(m, tea.KeyTab)
	if m.popup.pos == 0 {
		t.Fatal("category")
	}
	typeText(m, "roket")
	checkFrame(t, m)
	press(m, tea.KeyEnter)
	if !strings.HasSuffix(m.input, "🚀") {
		t.Fatal(m.input)
	}
}

func TestEmojiReactionPanel(t *testing.T) {
	m, f := create(t, 3)
	b := &reactionSpy{fake: f}
	m.b = b
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	typeText(m, "x")
	typeText(m, "+")
	if m.popup.kind != "emoji" {
		t.Fatal(m.popup.kind)
	}
	typeText(m, "rocket")
	execute(m, press(m, tea.KeyEnter))
	if !slices.Equal(b.reactions, []string{"🚀"}) || m.input != "" {
		t.Fatal(b.reactions, m.input)
	}
}

type mentionSpy struct {
	*fake
	ids       []string
	infoCalls int
}

func (b *mentionSpy) ChatInfo(context.Context, string, string) (wacli.ChatInfo, error) {
	b.infoCalls++
	return wacli.ChatInfo{JID: "one", Members: []wacli.Member{{Name: "Ada Kaya", JID: "12@lid"}, {Name: "Ece", JID: "34:2@s.whatsapp.net"}}}, nil
}
func (b *mentionSpy) SendText(_ context.Context, _, text, _, _ string, ids []string) error {
	b.ids = ids
	b.texts = append(b.texts, text)
	return nil
}

func TestMentionSendAndDelete(t *testing.T) {
	m, f := create(t, 3)
	b := &mentionSpy{fake: f}
	m.b = b
	m.chat.Kind = "group"
	execute(m, press(m, tea.KeyEnter))
	m.chat.Kind = "group"
	execute(m, typeText(m, "  @ad"))
	press(m, tea.KeyTab)
	if m.input != "  @Ada Kaya " {
		t.Fatal(m.input)
	}
	press(m, tea.KeyBackspace)
	if m.input != "  " || len(m.tags) != 0 {
		t.Fatal(m.input)
	}
	typeText(m, "@ad")
	press(m, tea.KeyEnter)
	typeText(m, "@ec")
	press(m, tea.KeyTab)
	typeText(m, "and @Ada Kaya!")
	press(m, tea.KeyHome)
	typeText(m, "Hi")
	execute(m, press(m, tea.KeyEnter))
	if b.infoCalls != 1 || !slices.Equal(b.ids, []string{"12@lid", "34:2@s.whatsapp.net"}) || !slices.Equal(b.texts, []string{"Hi  @12 @34 and @Ada Kaya!"}) {
		t.Fatal(b.infoCalls, b.ids, b.texts)
	}
}

func TestOpenUnreadAndJump(t *testing.T) {
	m, f := create(t, 40)
	resize(m, 80, 24)
	m.chat.UnreadCount = 14
	for i := range f.rows {
		f.rows[i].FromMe = false
	}
	m.accept(f.rows, page)
	execute(m, press(m, tea.KeyEnter))
	if m.offset != m.blocks[26].top-1 || m.follow || !strings.Contains(checkFrame(t, m), "14 okunmamış mesaj") {
		t.Fatal(m.offset, m.blocks[26].top, m.unreadID, m.dividerCount, checkFrame(t, m))
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
	if m.chat.JID != "two" || !m.opened {
		t.Fatal(m.chat)
	}
	m.setFocus(list)
	press(m, tea.KeyRight)
	if m.tab != unreadTab || len(m.filtered) != 1 {
		t.Fatal(m.filtered)
	}
}

func TestUnreadBeforeMessages(t *testing.T) {
	m, f := create(t, 8)
	m.loaded = false
	m.stored = nil
	m.chat.UnreadCount = 3
	execute(m, press(m, tea.KeyEnter))
	m.accept(f.rows, page)
	m.Update(change(nil))
	if m.unreadID != "id3" || m.dividerCount != 3 {
		t.Fatal(m.unreadID, m.dividerCount)
	}
}

func TestDraftFile(t *testing.T) {
	m, f := create(t, 1)
	press(m, tea.KeyEnter)
	typeText(m, "hello\nworld")
	m.files = []media.FileInfo{{Path: "private-file"}}
	press(m, tea.KeyEsc)
	press(m, tea.KeyEsc)
	press(m, tea.KeyDown)
	if !strings.Contains(checkFrame(t, m), "Taslak: hello world") {
		t.Fatal(checkFrame(t, m))
	}
	path, _ := settings.Path()
	path = filepath.Join(filepath.Dir(path), "drafts.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("not delayed", err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		if data, err := os.ReadFile(path); err == nil {
			if strings.Contains(string(data), "private-file") {
				t.Fatal("attachment leaked")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no draft saved")
		}
		time.Sleep(20 * time.Millisecond)
	}
	second := New(f, m.s)
	t.Cleanup(second.Cleanup)
	second.hinted = true
	execute(second, second.Init())
	if second.input != "hello\nworld" || second.cursor != len(second.input) || len(second.files) != 0 {
		t.Fatal(second.draft)
	}
	second.setFocus(box)
	execute(second, press(second, tea.KeyEnter))
	second.disk.close()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{}" {
		t.Fatal(string(data), err)
	}
}

func TestNotifications(t *testing.T) {
	m, f := create(t, 1)
	m.s.Notify = true
	now := time.Now()
	m.clock = func() time.Time { return now }
	var calls []string
	m.desktop = func(title, body string) error {
		calls = append(calls, title+" / "+body)
		return errors.New("unavailable")
	}
	refresh := func(i int) {
		f.chats[i].LastTS = now
		f.chats[i].UnreadCount++
		m.loadChats()
		_, cmd := m.Update(change(nil))
		execute(m, cmd)
	}
	m.chatsLoaded = false
	refresh(1)
	execute(m, press(m, tea.KeyEnter))
	refresh(0)
	f.chats[1].Muted = true
	refresh(1)
	if len(calls) != 0 {
		t.Fatal(calls)
	}
	f.chats[1].Muted = false
	f.chats[1].Kind = "group"
	f.chats[1].LastSender = "Ada"
	f.chats[1].LastPreview = "hi"
	refresh(1)
	refresh(1)
	m.Update(tea.BlurMsg{})
	m.s.NotifyPreview = false
	refresh(0)
	now = now.Add(5 * time.Second)
	refresh(1)
	if fmt.Sprint(calls) != "[Ada @ İki / hi Bir / Yeni mesaj Ada @ İki / Yeni mesaj]" || m.toast != "" {
		t.Fatal(calls, m.toast)
	}
}

func TestLanguagesAndFrames(t *testing.T) {
	if missing := i18n.Missing(); len(missing) != 0 {
		t.Fatal(missing)
	}
	m, f := create(t, 8)
	defer i18n.Set("tr")
	f.rows[7].Text = "*abc* 😃 https://example.org"
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	for _, lang := range []string{"tr", "en"} {
		i18n.Set(lang)
		clear(m.cache)
		for _, size := range [][2]int{{80, 24}, {120, 36}} {
			resize(m, size[0], size[1])
			frame := checkFrame(t, m)
			if !strings.Contains(frame, i18n.T("ui.placeholder")) {
				t.Fatal(frame)
			}
			for _, key := range []tea.KeyType{tea.KeyCtrlE, tea.KeyF2, tea.KeyF1} {
				press(m, key)
				checkFrame(t, m)
				if key == tea.KeyF1 {
					typeText(m, "ctrl+e")
					if !strings.Contains(checkFrame(t, m), i18n.T("ui.helpEmoji")) {
						t.Fatal("help search", m.popup.query, checkFrame(t, m))
					}
				}
				press(m, tea.KeyEsc)
			}
		}
	}
	if plural("ui.messages", 1) != "1 message" || plural("ui.messages", 3) != "3 messages" {
		t.Fatal("plural")
	}
	now := time.Date(2026, 12, 17, 10, 15, 0, 0, time.Local)
	if day(now, now, false) != "Today" || day(now.AddDate(0, 0, -1), now, false) != "Yesterday" ||
		day(now.AddDate(0, 0, -3), now, false) != "Monday, December 14" ||
		lastSeen(now.AddDate(0, 0, -1), now) != "last seen yesterday at 10:15" {
		t.Fatal("English date and time")
	}
}

func TestWelcomeAndLanguage(t *testing.T) {
	isolateConfig(t)
	defer i18n.Set("tr")
	prefs := settings.Default()
	prefs.Motion = settings.MotionOff
	m := New(&fake{}, prefs)
	t.Cleanup(m.Cleanup)
	resize(m, 80, 24)
	m.Update(m.Init()())
	if m.popup.kind != "welcome" {
		t.Fatal(m.popup.kind)
	}
	checkFrame(t, m)
	press(m, tea.KeyRight)
	press(m, tea.KeyRight)
	execute(m, press(m, tea.KeyEnter))
	if settings.Load().Language != "en" || i18n.Lang() != "en" {
		t.Fatal(settings.Load())
	}
	m.Update(m.Init()())
	if m.popup.kind != "" {
		t.Fatal("repeated welcome")
	}
	press(m, tea.KeyF2)
	for i, item := range m.popup.items {
		if item.label == "Language" {
			m.popup.pos = i
			execute(m, press(m, tea.KeyEnter))
			if m.popup.title != "Ayarlar" || settings.Load().Language != "" {
				t.Fatal(m.popup.title)
			}
			return
		}
	}
	t.Fatal("missing language setting")
}

func TestDistinctMentionRanges(t *testing.T) {
	d := draft{input: "@Ada and @Ada, @Ada", tags: []tag{{0, "Ada", "51@lid"}, {9, "Ada", "63@s.whatsapp.net"}}}
	d.replace(0, 0, "Hi ")
	wire, ids, _ := d.taggedText()
	if wire != "Hi @51 and @63, @Ada" || !slices.Equal(ids, []string{"51@lid", "63@s.whatsapp.net"}) {
		t.Fatal(wire, ids)
	}
	d.cursor = len("Hi @Ada ")
	d.erase(true)
	wire, ids, _ = d.taggedText()
	if wire != "Hi and @63, @Ada" || !slices.Equal(ids, []string{"63@s.whatsapp.net"}) {
		t.Fatal(wire, ids)
	}
}

func TestDraftAccountAndEdits(t *testing.T) {
	isolateConfig(t)
	first := New(&fake{}, settings.Default())
	first.loadDrafts("my-account")
	first.chat = wacli.Chat{JID: "a"}
	first.setInput("@Ada draft")
	first.tags = []tag{{0, "Ada", "51@lid"}}
	first.Cleanup()
	for _, owner := range []string{"another-account", "my-account"} {
		m := New(&fake{}, settings.Default())
		m.loadDrafts(owner)
		m.choose(wacli.Chat{JID: "a"}, false)
		wire, _, _ := m.taggedText()
		if owner == "my-account" && wire != "@51 draft" || owner != "my-account" && wire != "" {
			t.Fatal(owner, wire)
		}
		m.Cleanup()
	}
	m, _ := create(t, 1)
	press(m, tea.KeyEnter)
	typeText(m, "unfinished")
	m.selectID("id0", 1)
	m.act("e")
	m.insert("!")
	m.dismiss()
	if m.input != "unfinished" {
		t.Fatal(m.input)
	}
}

func TestEmojiPrefersFirstKeyword(t *testing.T) {
	if got := emojiMatches("fir"); len(got) == 0 || got[0].icon != "🔥" {
		t.Fatalf("fir -> %v", got[:min(3, len(got))])
	}
	if got := emojiMatches("kalp"); len(got) == 0 || got[0].icon != "❤️" {
		t.Fatalf("kalp -> %v", got[:min(3, len(got))])
	}
}
