package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func TestTabTotals(t *testing.T) {
	chats := []wacli.Chat{{Kind: "dm", Unread: true}, {Kind: "group", UnreadCount: 3}, {Kind: "channel", UnreadCount: 2}, {Kind: "dm", Archived: true, UnreadCount: 7}}
	n := tabCounts(chats)
	if n != (totals{6, 1, 3, 2, 7}) || n.rest(2) != 12 {
		t.Fatal(n)
	}
	m, _ := create(t, 0)
	m.chats = chats
	resize(m, 120, 36)
	if !strings.Contains(checkFrame(t, m), "Tümü (6)  Kişiler (1)  Diğer (12)") {
		t.Fatal(checkFrame(t, m))
	}
	m.chats = nil
	resize(m, 200, 60)
	if !strings.Contains(checkFrame(t, m), "Tümü  Kişiler  Gruplar  Kanallar  Arşiv") {
		t.Fatal(checkFrame(t, m))
	}
}

func TestSenderAvatarAndProfile(t *testing.T) {
	m, f := create(t, 4)
	m.chat.Kind = "group"
	m.setFocus(box)
	for i := range f.rows {
		v := &f.rows[i]
		v.FromMe = i == 3
		v.Timestamp = time.Unix(120, 0)
		v.SenderName, v.SenderJID = "ipek Kaya", "ipek"
		if i == 2 {
			v.SenderJID = "efe"
			v.SenderName = "Efe"
		}
	}
	m.accept(f.rows, page)
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
		resize(m, size[0], size[1])
		checkFrame(t, m)
		var senders []hit
		var bubbles []hit
		for _, h := range m.canvas.hits {
			switch h.action {
			case "sender":
				senders = append(senders, h)
			case "message":
				bubbles = append(bubbles, h)
			}
		}
		if len(senders) != 2 || len(bubbles) != 4 || bubbles[0].x != bubbles[1].x || bubbles[1].x != bubbles[2].x || senders[0].right()+1 != bubbles[0].x {
			t.Fatal(size, senders, bubbles)
		}
		for _, a := range senders {
			if a.w != 4 || a.h != 2 {
				t.Fatal(a)
			}
			execute(m, click(m, a.right()-1, a.end()-1))
			if m.popup.scope != f.rows[a.index].SenderJID || m.popup.kind != "info" {
				t.Fatal(a, m.popup)
			}
			checkFrame(t, m)
			press(m, tea.KeyEsc)
		}
		m.View()
		if (m.canvas.at(m.l.chat.x+2, 0).action == "info") != (size[1] >= 30) {
			t.Fatal(size)
		}
		execute(m, click(m, m.l.chat.x+2, 1))
		if m.popup.scope != m.chat.JID {
			t.Fatal("header")
		}
		checkFrame(t, m)
		click(m, 0, 0)
		if m.popup.kind != "" {
			t.Fatal("outside")
		}
	}
	if initials("ipek Kaya", "") != "İK" {
		t.Fatal("initials")
	}
	m.chat.Kind = "dm"
	m.Update(change(nil))
	for _, h := range m.canvasHits() {
		if h.action == "sender" {
			t.Fatal("dm")
		}
	}
}

type pictureSpy struct {
	*fake
	calls   chan pictureID
	release chan struct{}
}

func (b *pictureSpy) ProfilePicture(ctx context.Context, jid string, full bool) (string, error) {
	b.calls <- pictureID{jid, full}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-b.release:
	}
	return "", nil
}
func TestVisiblePictureLimit(t *testing.T) {
	b := &pictureSpy{&fake{}, make(chan pictureID, 100), make(chan struct{})}
	m := New(b, settings.Default())
	t.Cleanup(m.Cleanup)
	m.ready = true
	for i := range 40 {
		m.filtered = append(m.filtered, wacli.Chat{JID: fmt.Sprint(i)})
	}
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
	jobs := cmd().(tea.BatchMsg)
	if len(jobs) != 2 {
		t.Fatal(len(jobs))
	}
	done := make(chan tea.Msg, 2)
	for _, job := range jobs {
		go func() { done <- job() }()
	}
	seen := map[string]bool{}
	for range 2 {
		select {
		case k := <-b.calls:
			seen[k.jid] = true
		case <-time.After(3 * time.Second):
			t.Fatal("blocked")
		}
	}
	if !seen["0"] || !seen["1"] {
		t.Fatal(seen)
	}
	checkFrame(t, m)
	m.first = 15
	if _, more := m.Update(change(nil)); more != nil {
		t.Fatal("third request")
	}
	close(b.release)
	for range 2 {
		_, cmd = m.Update(<-done)
		execute(m, cmd)
	}
	for len(b.calls) > 0 {
		k := <-b.calls
		if seen[k.jid] {
			t.Fatal("retry", k)
		}
		seen[k.jid] = true
	}
	if len(seen) != m.capacity()+2 {
		t.Fatal(seen)
	}
	for i := m.first; i < m.first+m.capacity(); i++ {
		if !seen[fmt.Sprint(i)] {
			t.Fatal(seen)
		}
	}
	if _, cmd = m.Update(change(nil)); cmd != nil {
		t.Fatal("error was retried")
	}
}
func TestMyReaction(t *testing.T) {
	m, f := create(t, 2)
	rx := []wacli.Reaction{{Emoji: "👍", Sender: "Ali"}, {Emoji: "❤", FromMe: true}}
	f.rows[1].Reactions = rx
	m.accept(f.rows, page)
	m.Update(change(nil))
	if !strings.Contains(checkFrame(t, m), "❤️ Sen") {
		t.Fatal("own label")
	}
	m.detail.Reactions = rx
	if !strings.Contains(m.detailLines()[0], "Sen ❤️, 👍 Ali") {
		t.Fatal(m.detailLines())
	}
	f.rows[1].Reactions = append(rx, wacli.Reaction{Emoji: "❤️", Sender: "Ada"})
	m.accept(f.rows, page)
	m.Update(change(nil))
	if !strings.Contains(checkFrame(t, m), "❤️ 2") {
		t.Fatal("shared label")
	}
	for _, line := range m.canvas.rows {
		for _, r := range line {
			if r.s == "❤️ 2" && strings.Contains(r.style, rgb(m.t.amber)) && strings.Contains(r.style, rgb(blend(m.t.field, "#FFFFFF", .14))) {
				return
			}
		}
	}
	t.Fatal("own chip missing accent")
}

type slowPictures struct {
	*fake
	calls int
}

func (s *slowPictures) ProfilePicture(_ context.Context, jid string, full bool) (string, error) {
	s.calls++
	if s.calls == 1 {
		return "", errors.New("WhatsApp zamanında yanıt vermedi")
	}
	return "", nil
}

func runNow(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(300 * time.Millisecond):
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runNow(m, c)
		}
		return
	}
	_, more := m.Update(msg)
	runNow(m, more)
}

func TestPictureRetriesAfterTimeout(t *testing.T) {
	f := &fake{chats: []wacli.Chat{{JID: "one", Kind: "dm", Name: "Bir"}}}
	b := &slowPictures{fake: f}
	s := settings.Default()
	s.Avatars, s.Motion = true, settings.MotionOff
	m := New(b, s)
	m.hinted = true
	t.Cleanup(m.Cleanup)
	resize(m, 120, 36)
	runNow(m, m.Init())
	p := m.pictures[pictureID{"one", false}]
	if p == nil || p.fails != 1 || b.calls != 1 {
		t.Fatalf("first try: %+v calls %d", p, b.calls)
	}
	p.retry = time.Now().Add(-time.Second)
	runNow(m, func() tea.Msg { return change(func(*Model) {}) })
	if p := m.pictures[pictureID{"one", false}]; b.calls < 2 || p.fails != 0 {
		t.Fatalf("no retry after a timeout: calls %d %+v", b.calls, p)
	}
}
