package media

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type Player struct {
	mu       sync.Mutex
	path     string
	dur      time.Duration
	base     time.Duration
	started  time.Time
	speed    float64
	playing  bool
	finished bool
	silent   bool
	cancel   context.CancelFunc
	run      int
}

func NewPlayer() *Player { return &Player{speed: 1} }

func (p *Player) Play(path string, duration time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.killLocked()
	p.path, p.dur, p.base, p.finished, p.silent = path, duration, 0, false, false
	return p.startLocked()
}

func (p *Player) startLocked() error {
	p.killLocked()
	p.run++
	run := p.run
	p.started = time.Now()
	p.playing = true
	p.finished = false
	if p.silent {
		return nil
	}
	bin, err := exec.LookPath("ffplay")
	if err != nil {
		p.playing = false
		return errors.New(i18n.T("media.no_ffplay"))
	}
	args := []string{"-nodisp", "-vn", "-autoexit", "-loglevel", "quiet", "-ss", seconds(p.base)}
	if p.speed != 1 {
		args = append(args, "-af", "atempo="+strconv.FormatFloat(p.speed, 'f', 2, 64))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin, append(args, "-i", p.path)...)
	if err := proc.Start(cmd); err != nil {
		cancel()
		p.playing = false
		return err
	}
	p.cancel = cancel
	go func() {
		_ = cmd.Wait()
		cancel()
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.run == run && p.playing {
			p.playing = false
			p.finished = true
			p.base = 0
		}
	}()
	return nil
}

func (p *Player) killLocked() {
	p.run++
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.playing = false
}

func (p *Player) positionLocked() time.Duration {
	pos := p.base
	if p.playing {
		pos += time.Duration(float64(time.Since(p.started)) * p.speed)
	}
	if p.dur > 0 && pos > p.dur {
		pos = p.dur
	}
	return pos
}

func (p *Player) Toggle() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.path == "" {
		return nil
	}
	if p.playing {
		p.base = p.positionLocked()
		p.killLocked()
		return nil
	}
	return p.startLocked()
}

func (p *Player) Seek(delta time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seekLocked(p.positionLocked() + delta)
}

func (p *Player) SeekTo(pos time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seekLocked(pos)
}

func (p *Player) seekLocked(pos time.Duration) error {
	if p.path == "" {
		return nil
	}
	if pos < 0 {
		pos = 0
	}
	if p.dur > 0 && pos > p.dur-200*time.Millisecond {
		pos = p.dur - 200*time.Millisecond
		if pos < 0 {
			pos = 0
		}
	}
	p.base = pos
	p.finished = false
	if p.playing {
		return p.startLocked()
	}
	return nil
}

func (p *Player) SetSpeed(s float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s < 0.5 || s > 2 {
		return errors.New(i18n.T("media.bad_speed"))
	}
	p.base = p.positionLocked()
	p.speed = s
	if p.playing {
		return p.startLocked()
	}
	return nil
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.killLocked()
	p.path, p.base, p.dur, p.finished = "", 0, 0, false
}

func (p *Player) State() PlayerState {
	p.mu.Lock()
	defer p.mu.Unlock()
	pos := p.positionLocked()
	if p.silent && p.playing && p.dur > 0 && pos >= p.dur {
		p.playing, p.finished, p.base = false, true, 0
	}
	return PlayerState{Path: p.path, Playing: p.playing, Finished: p.finished, Position: pos, Duration: p.dur, Speed: p.speed}
}

func ProbeAudio(ctx context.Context, path string, bars int) (AudioInfo, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return AudioInfo{}, errors.New(i18n.T("media.no_ffmpeg"))
	}
	if bars < 1 {
		bars = 32
	}
	const rate = 8000
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-i", path, "-vn", "-ac", "1", "-ar", strconv.Itoa(rate), "-f", "s16le", "pipe:1")
	proc.Hide(cmd)
	raw, err := cmd.Output()
	if err != nil || len(raw) < 2 {
		return AudioInfo{}, errors.New(i18n.T("media.audio_unreadable"))
	}
	n := len(raw) / 2
	info := AudioInfo{Duration: time.Duration(float64(n) / rate * float64(time.Second)), Wave: make([]float64, bars)}
	peak := 0.0
	for b := 0; b < bars; b++ {
		from, to := b*n/bars, (b+1)*n/bars
		sum := 0.0
		for i := from; i < to; i++ {
			v := float64(int16(binary.LittleEndian.Uint16(raw[i*2:]))) / 32768
			sum += v * v
		}
		if to > from {
			info.Wave[b] = math.Sqrt(sum / float64(to-from))
		}
		peak = math.Max(peak, info.Wave[b])
	}
	if peak > 0 {
		for b := range info.Wave {
			info.Wave[b] = math.Pow(info.Wave[b]/peak, 0.7)
		}
	}
	return info, nil
}

func seconds(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', 3, 64) }
