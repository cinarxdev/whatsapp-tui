package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type ref struct{ chat, id string }
type download struct {
	busy, failed bool
	path, action string
	fraction     float64
}
type frameKey struct {
	path       string
	cols, rows int
	bg         string
}
type mediaRequest struct {
	key ref
	msg wacli.Message
}
type playback struct {
	wait             []mediaRequest
	downloads        map[ref]*download
	frames           map[frameKey]media.Frame
	rendering        map[frameKey]bool
	audio            map[string]media.AudioInfo
	probing          map[string]bool
	inFlight         int
	active, starting ref
	player           *media.Player
	video            *media.Video
	playSeq          int
}

func (m *Model) initMedia() {
	m.downloads = map[ref]*download{}
	m.frames = map[frameKey]media.Frame{}
	m.rendering = map[frameKey]bool{}
	m.audio = map[string]media.AudioInfo{}
	m.probing = map[string]bool{}
}
func (m *Model) keyOf(v wacli.Message) ref { return ref{m.chat.JID, v.ID} }
func (m *Model) path(v wacli.Message) string {
	if d := m.downloads[m.keyOf(v)]; d != nil && d.path != "" {
		return d.path
	}
	return v.LocalPath
}
func (m *Model) loading(v wacli.Message) bool {
	d := m.downloads[m.keyOf(v)]
	return d != nil && d.busy || m.starting == m.keyOf(v)
}
func photoType(k string) bool { return k == "image" || k == "sticker" }
func film(k string) bool      { return k == "video" || k == "gif" }
func visual(k string) bool    { return photoType(k) || film(k) }
func (m *Model) frameFor(v wacli.Message, big bool) frameKey {
	c, r, bg := min(44, m.maxWidth()), 14, m.bg(v)
	if v.MediaType == "sticker" {
		c, r = min(c, 20), 8
	}
	if big {
		c, r, bg = max(1, m.l.chat.w-2), max(1, m.l.chat.h-3), m.t.base
	}
	return frameKey{m.path(v), c, r, bg}
}
func (m *Model) renderFrame(k frameKey) {
	if _, ok := m.frames[k]; ok || m.rendering[k] || len(m.rendering) >= 2 || k.path == "" {
		return
	}
	m.rendering[k] = true
	m.run(func(ctx context.Context) change {
		f, err := media.RenderImage(k.path, k.cols, k.rows, k.bg)
		return func(m *Model) {
			delete(m.rendering, k)
			if len(m.frames) > 128 {
				clear(m.frames)
				m.eachPane(func() { clear(m.cache) })
			}
			m.frames[k] = f
			m.invalidatePath(k.path)
			if err != nil && m.photo != "" {
				m.issue(err, i18n.T("ui.renderFailed"))
			}
		}
	})
}
func (m *Model) visibleMedia() {
	if m.l.chat.w == 0 {
		return
	}
	if i := m.index(m.photo); i >= 0 {
		m.renderFrame(m.frameFor(m.messages[i], true))
	}
	start := clamp(m.fileStart, len(m.files)-3)
	for _, f := range m.files[start:min(start+3, len(m.files))] {
		if f.Kind == "image" {
			m.renderFrame(frameKey{f.Path, 8, 2, m.t.side})
		}
	}
	for i := m.firstVisible(); i < len(m.messages) && m.visible(m.blocks[i]); i++ {
		v := m.messages[i]
		if v.Revoked {
			continue
		}
		path := m.path(v)
		if path == "" {
			if m.s.AutoPhotos && visual(v.MediaType) && m.inFlight < 2 && m.downloads[m.keyOf(v)] == nil {
				m.download(v, "", -1)
			}
			continue
		}
		if visual(v.MediaType) {
			m.renderFrame(m.frameFor(v, false))
		}
		if v.MediaType == "audio" && m.starting != m.keyOf(v) && !m.probing[path] && len(m.probing) < 2 {
			if _, ok := m.audio[path]; ok {
				continue
			}
			m.probing[path] = true
			m.run(func(ctx context.Context) change {
				info, _ := media.ProbeAudio(ctx, path, 40)
				return func(m *Model) {
					delete(m.probing, path)
					m.audio[path] = info
					m.invalidatePath(path)
				}
			})
		}
	}
}
func (m *Model) download(v wacli.Message, action string, frac float64) {
	k := m.keyOf(v)
	if action == "photo" {
		m.photo = v.ID
		action = ""
	}
	if action == "play" && m.active != k {
		if m.starting == k {
			return
		}
		m.stopPlaying()
	}
	if path := m.path(v); path != "" {
		m.use(v, path, action, frac)
		return
	}
	if d := m.downloads[k]; d != nil && d.busy {
		if action != "" {
			d.action, d.fraction = action, frac
		}
		return
	}
	m.downloads[k] = &download{busy: true, action: action, fraction: frac}
	delete(m.cache, v.ID)
	m.wait = append(m.wait, mediaRequest{k, v})
	m.pumpDownloads()
}
func (m *Model) pumpDownloads() {
	if len(m.wait) == 0 || m.inFlight >= 2 {
		return
	}
	k, v := m.wait[0].key, m.wait[0].msg
	m.wait = m.wait[1:]
	d := m.downloads[k]
	m.inFlight++
	b := m.b
	m.queue(m.task(2*time.Minute, func(ctx context.Context) change {
		path, err := b.DownloadMedia(ctx, k.chat, k.id)
		return func(m *Model) {
			m.inFlight--
			m.pumpDownloads()
			d.busy = false
			d.failed = err != nil || path == ""
			if !d.failed {
				d.path = path
			}
			if !m.inChat(k.chat, func() {
				delete(m.cache, v.ID)
				if d.failed {
					if d.action != "" {
						m.issue(err, i18n.T("ui.downloadFailed"))
					}
					return
				}
				m.use(v, path, d.action, d.fraction)
			}) {
				if !d.failed && d.action == "save" {
					m.use(v, path, d.action, d.fraction)
				}
				return
			}
		}
	}))
}
func (m *Model) use(v wacli.Message, path, action string, frac float64) {
	switch action {
	case "play":
		m.play(v, path, frac)

	case "external":
		m.run(func(ctx context.Context) change {
			revealed, err := media.OpenExternal(path)
			return func(m *Model) {
				if !m.issue(err, i18n.T("ui.openFailed")) && revealed {
					m.notify(i18n.T("ui.revealed"), false)
				}
			}
		})
	case "save":
		dir := m.s.DownloadFolder
		m.run(func(ctx context.Context) change {
			dest, err := saveAs(path, dir)
			return func(m *Model) {
				if !m.issue(err, i18n.T("ui.saveFailed")) {
					m.notify(i18n.T("ui.saved", dest), false)
				}
			}
		})
	}
}
func saveAs(src, dir string) (string, error) {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, "Downloads")
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	name := filepath.Base(src)
	ext := filepath.Ext(name)
	for i := 0; ; i++ {
		file := name
		if i > 0 {
			file = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext)
		}
		dest := filepath.Join(dir, file)
		out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, in)
		closeErr := out.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(dest)
		}
		return dest, err
	}
}
func (m *Model) spinner() string {
	if !m.enabled("spinner") {
		return "⠋"
	}
	return [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.spin%10]
}
func (m *Model) animate() {
	interval := 100 * time.Millisecond
	switch {
	case len(m.globalEffects) > 0 || m.anyPane(func() bool { return len(m.effects) > 0 }):
		interval = time.Second / 30
	case m.video != nil && m.state().Playing:
		interval = time.Second / 15
	case m.anyPane(m.looping):
		interval = 75 * time.Millisecond
	case m.anyPane(func() bool {
		return m.recording() || m.enabled("spinner") && (m.backfilling || m.inFlight > 0 || m.starting.id != "")
	}):
	case m.active.id != "" && (m.state().Playing || m.state().Finished):
	default:
		m.ticking = false
		return
	}
	if m.ticking && m.tickInterval <= interval {
		return
	}
	m.tickInterval = interval
	m.tickSeq++
	seq := m.tickSeq
	m.ticking = true
	m.queue(tea.Tick(interval, func(time.Time) tea.Msg {
		return change(func(m *Model) {
			if !m.ticking || seq != m.tickSeq {
				m.unchanged = true
				return
			}
			m.ticking = false
			m.spin++
			if m.active.id != "" && m.state().Finished {
				m.inChat(m.active.chat, m.finishPlayback)
			}
		})
	}))
}

func (m *Model) invalidatePath(path string) {
	m.eachPane(func() {
		for _, msg := range m.messages {
			if m.path(msg) == path {
				delete(m.cache, msg.ID)
			}
		}
	})
}

func (m *Model) finishPlayback() {
	i := m.index(m.active.id)
	auto := m.player != nil && m.s.AutoVoice
	m.stopPlaying()
	if !auto || i < 0 {
		return
	}
	for _, v := range m.messages[i+1:] {
		if v.MediaType != "audio" || v.Revoked {
			continue
		}
		if m.focus == selection && m.selected == m.messages[i].ID {
			m.selectID(v.ID, 1)
		}
		m.download(v, "play", -1)
		return
	}
}
