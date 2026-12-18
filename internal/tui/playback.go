package tui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) state() media.PlayerState {
	if m.video != nil {
		return m.video.State()
	}
	if m.player != nil {
		return m.player.State()
	}
	return media.PlayerState{Speed: 1}
}
func (m *Model) stopPlaying() {
	m.playSeq++
	m.inChat(m.active.chat, func() { delete(m.cache, m.active.id) })
	m.inChat(m.starting.chat, func() { delete(m.cache, m.starting.id) })
	if m.video != nil {
		m.video.Stop()
		m.video = nil
	}
	if m.player != nil {
		m.player.Stop()
		m.player = nil
	}
	m.active, m.starting = ref{}, ref{}
	for _, d := range m.downloads {
		if d.action == "play" {
			d.action = ""
		}
	}
}
func (m *Model) closeMedia() {
	if m.recCancel != nil {
		m.recCancel()
	}
	if m.rec != nil {
		m.rec.Cancel()
		m.rec = nil
	}
}
func (m *Model) play(v wacli.Message, path string, frac float64) {
	k := m.keyOf(v)
	if m.active == k {
		if frac >= 0 && m.player != nil {
			m.issue(m.player.SeekTo(time.Duration(float64(m.state().Duration)*frac)), i18n.T("ui.seekFailed"))
			return
		}
		m.control(" ")
		return
	}
	m.stopPlaying()
	m.starting = k
	seq := m.playSeq
	info := m.audio[path]
	size := m.frameFor(v, false)
	parent := m.ctx
	m.run(func(ctx context.Context) change {
		var p *media.Player
		var video *media.Video
		var err error
		if film(v.MediaType) {
			video, err = media.StartVideo(path, size.cols, size.rows, v.MediaType == "gif")
		} else {
			if info.Duration == 0 {
				info, _ = media.ProbeAudio(ctx, path, 40)
			}
			p = media.NewPlayer()
			err = p.Play(path, info.Duration)
			if err == nil && frac >= 0 {
				err = p.SeekTo(time.Duration(float64(info.Duration) * frac))
			}
		}
		stop := func() {
			if p != nil {
				p.Stop()
			}
			if video != nil {
				video.Stop()
			}
		}
		release := context.AfterFunc(parent, stop)
		return func(m *Model) {
			release()
			if seq != m.playSeq {
				stop()
				return
			}
			m.starting = ref{}
			m.inChat(k.chat, func() { delete(m.cache, k.id) })
			if m.issue(err, i18n.T("ui.playFailed")) {
				stop()
				return
			}
			m.active, m.player, m.video = k, p, video
			if p != nil {
				m.audio[path] = info
			}
		}
	})
}
func (m *Model) control(key string) {
	if m.active.id == "" {
		return
	}
	var err error
	switch key {
	case " ", "space", "enter":
		if m.video != nil {
			err = m.video.Toggle()
		} else {
			err = m.player.Toggle()
		}
	case "left", "right":
		delta := 5 * time.Second
		if key == "left" {
			delta = -delta
		}
		if m.video != nil {
			err = m.video.Seek(delta)
		} else {
			err = m.player.Seek(delta)
		}
	case "h":
		if m.player != nil {
			speed := m.state().Speed + 0.5
			if speed > 2 {
				speed = 1
			}
			err = m.player.SetSpeed(speed)
		}
	}
	m.issue(err, i18n.T("ui.controlFailed"))
}
func wave(levels []float64) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	var b strings.Builder
	for _, v := range levels {
		b.WriteRune(bars[clamp(int(v*7), 7)])
	}
	return b.String()
}
func (m *Model) audioRows(b *bubble, v wacli.Message) {
	t := m.t
	info := m.audio[m.path(v)]
	st := media.PlayerState{Speed: 1, Duration: info.Duration}
	active := m.active == m.keyOf(v)
	if active {
		st = m.state()
	}
	label := "▶  "
	if st.Playing {
		label = "▮▮ "
	}
	tail := i18n.T("ui.voice")
	if st.Duration > 0 {
		tail = duration(st.Position) + " / " + duration(st.Duration)
	}
	if m.loading(v) {
		label = m.spinner() + "  "
		tail = i18n.T("ui.downloading")
		if m.starting == m.keyOf(v) {
			tail = i18n.T("ui.opening")
		}
	}
	span := min(56, b.limit)
	reserve := 7
	if tick, _ := t.tick(v.Tick); tick != "" {
		reserve += 1 + width(tick)
	}
	if span-reserve < 21 {
		reserve = 0
	}
	n := max(1, span-reserve-18)
	levels := make([]float64, n)
	for i := range levels {
		if len(info.Wave) > 0 {
			levels[i] = info.Wave[i*len(info.Wave)/n]
		}
	}
	progress := 0
	if st.Duration > 0 {
		progress = clamp(int(float64(n)*float64(st.Position)/float64(st.Duration)), n)
	}
	r := row{action: "play"}
	r.add(label, t.green, "play", true)
	if st.Duration > 0 && !m.loading(v) {
		r.waveStart, r.waveWidth = r.w, n
	}
	r.add(wave(levels[:progress]), t.green, "", false)
	r.add(wave(levels[progress:]), t.dim, "", false)
	r.add(cut("  "+tail, span-reserve-r.w), t.muted, "", false)
	b.w = max(b.w, span)
	b.push(r)
	if active {
		speed := map[float64]string{1: "1x", 1.5: i18n.T("ui.speed"), 2: "2x"}[st.Speed]
		verb := i18n.T("ui.pause")
		if !st.Playing {
			verb = i18n.T("ui.resume")
		}
		hint := i18n.T("ui.playControls", verb, speed)
		if width(hint)+reserve > span {
			hint = i18n.T("ui.playCompact", verb, speed)
		}
		b.line(hint, t.muted, "play", false)
	}
}
func (m *Model) mediaRows(b *bubble, v wacli.Message) {
	t, k := m.t, v.MediaType
	d := m.downloads[m.keyOf(v)]
	label := kindLabel(k)
	if !visual(k) && k != "audio" {
		size := "  " + media.HumanSize(v.Size)
		b.line(cut(display(v.Filename, label), b.limit-width(size))+size, t.text, "document", true)
	}
	switch {
	case k == "audio" && (d == nil || !d.failed):
		m.audioRows(b, v)
	case m.loading(v):
		text := i18n.T("ui.downloading")
		if m.starting == m.keyOf(v) {
			text = i18n.T("ui.opening")
		}
		b.line(m.spinner()+" "+text, t.green, "media", false)
	case d != nil && d.failed:
		for _, line := range wrap(i18n.T("ui.downloadRetry"), b.limit) {
			b.line(line, t.red, "media", false)
		}

	case visual(k):
		f, ok := m.frames[m.frameFor(v, false)]
		if m.active == m.keyOf(v) && m.video != nil {
			if fr := m.video.Frame(); fr.Cols > 0 {
				f = fr
			}
		}
		if f.Cols > 0 {
			b.picture(f, "media", t)
		} else if ok {
			b.line(i18n.T("ui.imageFailed"), t.red, "media", false)
		} else {
			b.line(i18n.T("ui.clickOpen", label), t.muted, "media", false)
		}
		if film(k) {
			button := "▶ " + label
			if m.active == m.keyOf(v) && m.state().Playing {
				button = i18n.T("ui.pauseButton")
			}
			b.line(button, t.green, "media", false)
		}
	default:
		text := i18n.T("ui.download")
		if m.path(v) != "" {
			text = i18n.T("ui.open")
		}
		b.line(text, t.text, "document", false)
	}
}
func (m *Model) photoView() {
	s, t, r := m.canvas, m.t, m.l.chat
	s.fill(r, t.base)
	s.mark(r, "closephoto", "", 0)
	i := m.index(m.photo)
	if i < 0 {
		return
	}
	v := m.messages[i]
	f, ok := m.frames[m.frameFor(v, true)]
	if f.Cols > 0 {
		for j, line := range strings.Split(f.Text, "\n") {
			s.put(r.x+(r.w-f.Cols)/2, (r.h-f.Rows)/2+j, line, t.text, t.base, false)
		}
		s.image(rect{r.x + (r.w-f.Cols)/2, (r.h - f.Rows) / 2, f.Cols, f.Rows}, r, f.Sixel)
	} else {
		text := i18n.T("ui.preparing")
		d := m.downloads[m.keyOf(v)]
		switch {
		case d != nil && d.busy:
			text = m.spinner() + " " + i18n.T("ui.downloading")
		case d != nil && d.failed:
			text = cut(i18n.T("ui.downloadRetry"), r.w)
			s.mark(rect{r.x + (r.w-width(text))/2, r.h / 2, width(text), 1}, "retryphoto", v.ID, i)
		case ok:
			text = i18n.T("ui.photoFailed")
		}
		s.center(r, r.h/2, text, t.muted, t.base)
	}
	m.button(r.x+2, 0, i18n.T("ui.previous"), t.muted, t.base, "prevphoto")
	m.button(r.x+13, 0, i18n.T("ui.next"), t.muted, t.base, "nextphoto")
	m.button(r.right()-10, 0, i18n.T("ui.close"), t.amber, t.base, "closephoto")
	if m.notice() != "" {
		fg := t.muted
		if m.toastErr {
			fg = t.red
		}
		s.center(r, r.h-1, m.notice(), fg, t.base)
	} else {
		s.center(r, r.h-1, single(v.Text), t.text, t.base)
	}
}
func (m *Model) nextPhoto(dir int) {
	for i := m.index(m.photo) + dir; i >= 0 && i < len(m.messages); i += dir {
		v := m.messages[i]
		if !v.Revoked && photoType(v.MediaType) {
			m.selectID(v.ID, dir)
			m.download(v, "photo", -1)
			return
		}
	}
}
func (m *Model) recording() bool { return m.recCancel != nil }
func (m *Model) record() {
	if m.anyPane(m.recording) || m.chat.JID == "" {
		return
	}
	m.stopPlaying()
	m.setFocus(box)
	ctx, cancel := context.WithCancel(m.ctx)
	m.recCancel = cancel
	m.recSeq++
	owner, seq := m.pane, m.recSeq
	m.queue(func() tea.Msg {
		probe, done := context.WithTimeout(ctx, 15*time.Second)
		defer done()
		rec, err := media.StartRecording(probe)
		release := context.AfterFunc(ctx, func() {
			if rec != nil {
				rec.Cancel()
			}
		})
		return change(func(m *Model) {
			if !release() {
				return
			}
			if seq != owner.recSeq {
				if rec != nil {
					rec.Cancel()
				}
				return
			}
			if m.issue(err, i18n.T("ui.recordFailed")) {
				m.withPane(owner, m.cancelRecord)
				return
			}
			owner.rec = rec
		})
	})
}
func (m *Model) cancelRecord() {
	m.recSeq++
	if m.recCancel != nil {
		m.recCancel()
		m.recCancel = nil
	}
	if rec := m.rec; rec != nil {
		m.rec = nil
		m.queue(func() tea.Msg { rec.Cancel(); return nil })
	}
}
func (m *Model) finishRecord() {
	rec := m.rec
	if rec == nil {
		return
	}
	m.rec = nil
	m.cancelRecord()
	id, reply := m.chat.JID, m.reply
	m.reply = wacli.Message{}
	m.run(func(ctx context.Context) change {
		path, err := rec.Stop()
		if ctx.Err() != nil && path != "" {
			_ = os.Remove(path)
			return nil
		}
		return func(m *Model) {
			if m.issue(err, i18n.T("ui.captureFailed")) {
				return
			}
			f, err := media.Describe(path)
			if !m.issue(err, i18n.T("ui.recordOpenFailed")) {
				m.sendFile(id, f, "", false, true, reply)
			}
		}
	})
}
