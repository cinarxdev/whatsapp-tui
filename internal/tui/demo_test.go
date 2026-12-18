package tui

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/demo"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type demoPictures struct {
	wacli.Backend
	calls map[pictureID]int
}

func (b *demoPictures) ProfilePicture(ctx context.Context, jid string, full bool) (string, error) {
	b.calls[pictureID{jid, full}]++
	return b.Backend.ProfilePicture(ctx, jid, full)
}
func TestDemo(t *testing.T) {
	b, err := demo.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	chats, err := b.ListChats(ctx, 100)
	if err != nil || len(chats) == 0 {
		t.Fatal(err)
	}
	s := settings.Default()
	s.AutoPhotos = false
	t.Run("profile pictures", func(t *testing.T) {
		spy := &demoPictures{b, make(map[pictureID]int)}
		prefs := s
		prefs.Motion = settings.MotionOff
		model := New(spy, prefs)
		t.Cleanup(model.Cleanup)
		model.ready = true
		model.chat = chats[0]
		model.filtered = chats
		model.setFocus(box)
		_, cmd := model.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
		execute(model, cmd)
		checkFrame(t, model)
		key := pictureID{model.chat.JID, false}
		small := model.pictures[key]
		if small == nil || small.frame.Cols != 4 || small.frame.Rows != 2 || spy.calls[key] != 1 {
			t.Fatal("small avatar", small)
		}
		execute(model, click(model, model.l.chat.x+2, 1))
		key.full = true
		for _, size := range [][2]int{{120, 36}, {60, 18}, {80, 24}, {200, 60}} {
			_, cmd = model.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			execute(model, cmd)
			view := checkFrame(t, model)
			picture := model.pictures[key]
			if picture == nil || picture.frame.Rows != model.profilePictureRect().h || picture.frame.Rows <= 2 || spy.calls[key] != 1 || !strings.Contains(view, "5 üye") || !strings.Contains(view, "Deniz Aksoy") {
				t.Fatal(size, spy.calls, view)
			}
		}
		press(model, tea.KeyEsc)
		model.s.Avatars = false
		execute(model, click(model, model.l.chat.x+2, 1))
		if model.profilePictureRect().h != 0 || !strings.Contains(checkFrame(t, model), "5 üye") {
			t.Fatal("profile when disabled")
		}
	})
	m := New(b, s)
	t.Cleanup(m.Cleanup)
	m.ready = true
	m.chats = chats
	m.chat = chats[0]
	m.filtered = chats
	resize(m, 120, 36)
	var voice, photo, video wacli.Message
	for _, c := range chats {
		rows, err := b.ListMessages(ctx, c.JID, 500)
		if err != nil {
			t.Fatal(err)
		}
		m.resetHistory()
		m.chat = c
		m.stored = nil
		m.accept(rows, 500)
		for _, v := range rows {
			if v.MediaType == "image" {
				photo = v
			}
			if v.MediaType == "video" {
				video = v
			}
			if v.MediaType == "audio" && voice.ID == "" {
				voice = v
			}
		}
		m.info[c.JID], _ = b.ChatInfo(ctx, c.JID, c.Kind)
		for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
			m.setFocus(list)
			resize(m, size[0], size[1])
			checkFrame(t, m)
			m.setFocus(box)
			m.Update(change(nil))
			checkFrame(t, m)
			press(m, tea.KeyUp)
			checkFrame(t, m)
			m.details = true
			if c.JID == chats[0].JID {
				for _, v := range rows {
					if v.ReadCount > 0 && len(v.Reactions) > 0 {
						m.selectID(v.ID, 1)
					}
				}
			}
			_, cmd := m.Update(change(nil))
			execute(m, cmd)
			plain := checkFrame(t, m)
			if c.JID == chats[0].JID {
				t.Logf("%dx%d\n%s", m.w, m.h, plain)
			}
			for _, key := range []tea.KeyType{tea.KeyF1, tea.KeyF2, tea.KeyCtrlK, tea.KeyCtrlF} {
				press(m, key)
				checkFrame(t, m)
				press(m, tea.KeyEsc)
			}
			typeText(m, "x")
			checkFrame(t, m)
			press(m, tea.KeyEsc)
			m.details = false
		}
	}
	t.Run("inline photo", func(t *testing.T) {
		if photo.ID == "" {
			t.Fatal("missing demo photo")
		}
		path, err := b.DownloadMedia(ctx, photo.ChatJID, photo.ID)
		if err != nil {
			t.Fatal(err)
		}
		photo.LocalPath = path
		m.resetHistory()
		m.stored = nil
		m.chat = wacli.Chat{JID: photo.ChatJID}
		m.setFocus(box)
		m.accept([]wacli.Message{photo}, 60)
		_, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
		execute(m, cmd)
		checkFrame(t, m)
		if len(m.blocks[0].b.rows) < 10 {
			t.Fatal("small image missing")
		}
		for _, a := range m.canvas.hits {
			if a.action == "media" {
				execute(m, click(m, a.x, a.y))
				if m.photo != photo.ID || m.frames[m.frameFor(photo, true)].Cols == 0 {
					t.Fatal("large image missing")
				}
				checkFrame(t, m)
				if m.canvas.at(m.l.box.x, m.l.box.y).action != "closephoto" {
					t.Fatal("composer covered photo")
				}
				press(m, tea.KeyEsc)
				if m.photo != "" {
					t.Fatal("photo did not close")
				}
				return
			}
		}
		t.Fatal("missing photo click")
	})
	t.Run("inline video", func(t *testing.T) {
		if video.ID == "" {
			t.Skip("ffmpeg unavailable")
		}
		if _, err := exec.LookPath("ffplay"); err != nil {
			t.Skip("ffplay unavailable")
		}
		t.Setenv("SDL_AUDIODRIVER", "dummy")
		path, err := b.DownloadMedia(ctx, video.ChatJID, video.ID)
		if err != nil {
			t.Fatal(err)
		}
		video.LocalPath = path
		m := New(b, s)
		t.Cleanup(m.Cleanup)
		m.ready = true
		m.chat = wacli.Chat{JID: video.ChatJID}
		m.setFocus(box)
		m.accept([]wacli.Message{video}, 60)
		_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		execute(m, cmd)
		if len(m.blocks[0].b.rows) < 8 {
			t.Fatal("video thumbnail missing")
		}
		execute(m, press(m, tea.KeyUp))
		batch := press(m, tea.KeyEnter)().(tea.BatchMsg)
		m.Update(batch[0]())
		if m.video == nil || !m.state().Playing {
			t.Fatal("video did not start", m.toast)
		}
		checkFrame(t, m)
		m.stopPlaying()
		m.ticking = false
	})
	if voice.ID == "" {
		t.Fatal("demo has no audio")
	}
	t.Run("inline audio", func(t *testing.T) {
		if _, err := exec.LookPath("ffplay"); err != nil {
			t.Skip("ffplay unavailable")
		}
		t.Setenv("SDL_AUDIODRIVER", "dummy")
		m := New(b, s)
		t.Cleanup(m.Cleanup)
		m.ready = true
		m.chat = wacli.Chat{Kind: "dm", JID: voice.ChatJID}
		m.accept([]wacli.Message{voice}, 60)
		m.setFocus(box)
		_, initial := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		execute(m, initial)
		checkFrame(t, m)
		var h hit
		for _, a := range m.canvas.hits {
			if a.action == "play" {
				h = a
				break
			}
		}
		if h.id == "" {
			t.Fatal("play button missing")
		}
		cmd := click(m, h.x, h.y)
		if !strings.Contains(checkFrame(t, m), "İndiriliyor") {
			t.Fatal("no downloading state")
		}
		batch := cmd().(tea.BatchMsg)
		_, cmd = m.Update(batch[0]())
		if cmd == nil {
			t.Fatal("player did not start")
		}
		msg := cmd()
		if more, ok := msg.(tea.BatchMsg); ok {
			msg = more[0]()
		}
		m.Update(msg)
		if m.active.id != voice.ID || !m.state().Playing || m.popup.kind != "" {
			t.Fatalf("state %v %s", m.state(), m.toast)
		}
		if !strings.Contains(checkFrame(t, m), "duraklat") {
			t.Fatal("no inline controls")
		}
		typeText(m, "h")
		if m.state().Speed != 1.5 {
			t.Fatal("speed")
		}
		press(m, tea.KeySpace)
		if m.state().Playing {
			t.Fatal("pause")
		}
		for _, a := range m.canvasHits() {
			if a.action == "wave" {
				click(m, a.x+a.w/2, a.y)
				if m.state().Position < m.state().Duration/3 {
					t.Fatal("seek")
				}
				return
			}
		}
		t.Fatal("wave hit missing")
	})
}
func (m *Model) canvasHits() []hit { m.View(); return m.canvas.hits }
