package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func RenderImage(path string, maxCols, maxRows int, bg string) (Frame, error) {
	img, err := decode(path)
	if err != nil {
		return Frame{}, fmt.Errorf(i18n.T("media.image_failed"), err)
	}
	b := img.Bounds()
	w, h := fit(b.Dx(), b.Dy(), maxCols, maxRows)
	if w == 0 {
		return Frame{}, errors.New(i18n.T("media.image_empty"))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	br, bgc, bb := parseHex(bg)
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = br, bgc, bb, 255
	}
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	rgb := make([]byte, w*h*3)
	for i := 0; i < w*h; i++ {
		copy(rgb[i*3:i*3+3], dst.Pix[i*4:i*4+3])
	}
	f := halfBlocks(rgb, w, h)
	if SixelEnabled() {
		f.Sixel = sixel(img, f.Cols, f.Rows, [3]byte{br, bgc, bb})
	}
	return f, nil
}

func fit(srcW, srcH, maxCols, maxRows int) (int, int) {
	if srcW <= 0 || srcH <= 0 || maxCols < 1 || maxRows < 1 {
		return 0, 0
	}
	scale := min(float64(maxCols)/float64(srcW), float64(maxRows*2)/float64(srcH))
	w := max(1, int(float64(srcW)*scale+0.5))
	h := max(2, int(float64(srcH)*scale+0.5))
	h += h % 2
	return min(w, maxCols), min(h, maxRows*2)
}

func decode(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	img, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr == nil {
		return img, nil
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, decErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-i", path, "-frames:v", "1", "-f", "image2pipe", "-c:v", "png", "pipe:1")
	proc.Hide(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return nil, decErr
	}
	img, _, err = image.Decode(bytes.NewReader(raw))
	return img, err
}

func halfBlocks(rgb []byte, w, h int) Frame {
	var sb strings.Builder
	sb.Grow(w * h * 12)
	for y := 0; y+1 < h; y += 2 {
		if y > 0 {
			sb.WriteByte('\n')
		}
		var last [6]byte
		for x := 0; x < w; x++ {
			t, b := (y*w+x)*3, ((y+1)*w+x)*3
			cur := [6]byte{rgb[t], rgb[t+1], rgb[t+2], rgb[b], rgb[b+1], rgb[b+2]}
			if x == 0 || cur != last {
				sb.WriteString("\x1b[38;2;")
				writeRGB(&sb, cur[0], cur[1], cur[2])
				sb.WriteString(";48;2;")
				writeRGB(&sb, cur[3], cur[4], cur[5])
				sb.WriteByte('m')
				last = cur
			}
			sb.WriteString("▀")
		}
		sb.WriteString("\x1b[0m")
	}
	return Frame{Text: sb.String(), Cols: w, Rows: h / 2}
}

func writeRGB(sb *strings.Builder, r, g, b byte) {
	sb.WriteString(strconv.Itoa(int(r)))
	sb.WriteByte(';')
	sb.WriteString(strconv.Itoa(int(g)))
	sb.WriteByte(';')
	sb.WriteString(strconv.Itoa(int(b)))
}

func parseHex(s string) (byte, byte, byte) {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return byte(v >> 16), byte(v >> 8), byte(v)
}

type Video struct {
	player *Player
	path   string
	w, h   int
	loop   bool

	mu     sync.Mutex
	frame  Frame
	cancel context.CancelFunc
	closed bool
}

func StartVideo(path string, maxCols, maxRows int, loop bool) (*Video, error) {
	srcW, srcH, dur, hasAudio, err := probeVideo(path)
	if err != nil {
		return nil, err
	}
	w, h := fit(srcW, srcH, maxCols, maxRows)
	if w == 0 {
		return nil, errors.New(i18n.T("media.video_failed"))
	}
	v := &Video{player: NewPlayer(), path: path, w: w, h: h, loop: loop}
	v.player.path, v.player.dur, v.player.silent = path, dur, !hasAudio
	if err := v.play(); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *Video) play() error {
	v.player.mu.Lock()
	from := v.player.base
	err := v.player.startLocked()
	v.player.mu.Unlock()
	if err != nil {
		return err
	}
	return v.startFrames(from)
}

func (v *Video) startFrames(from time.Duration) error {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New(i18n.T("media.no_ffmpeg"))
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return nil
	}
	if v.cancel != nil {
		v.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	args := []string{"-v", "error"}
	if v.loop {
		args = append(args, "-stream_loop", "-1")
	}
	args = append(args, "-re", "-ss", seconds(from), "-i", v.path, "-an",
		"-vf", fmt.Sprintf("fps=15,scale=%d:%d", v.w, v.h), "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	if err := proc.Start(cmd); err != nil {
		cancel()
		return err
	}
	go func() {
		defer cancel()
		buf := make([]byte, v.w*v.h*3)
		for {
			if _, err := io.ReadFull(out, buf); err != nil {
				break
			}
			fr := halfBlocks(buf, v.w, v.h)
			v.mu.Lock()
			if ctx.Err() == nil {
				v.frame = fr
			}
			v.mu.Unlock()
		}
		_ = cmd.Wait()
	}()
	return nil
}

func (v *Video) stopFrames() {
	v.mu.Lock()
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.mu.Unlock()
}

func (v *Video) Frame() Frame {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.frame
}

func (v *Video) State() PlayerState {
	st := v.player.State()
	if v.loop && st.Finished {
		st.Finished, st.Playing = false, true
	}
	return st
}

func (v *Video) Toggle() error {
	if v.player.State().Playing {
		v.stopFrames()
		return v.player.Toggle()
	}
	return v.play()
}

func (v *Video) Seek(delta time.Duration) error {
	if err := v.player.Seek(delta); err != nil {
		return err
	}
	if st := v.player.State(); st.Playing {
		return v.startFrames(st.Position)
	}
	return nil
}

func (v *Video) Stop() {
	v.mu.Lock()
	v.closed = true
	v.mu.Unlock()
	v.stopFrames()
	v.player.Stop()
}

func probeVideo(path string) (w, h int, dur time.Duration, hasAudio bool, err error) {
	bin, lerr := exec.LookPath("ffprobe")
	if lerr != nil {
		return 0, 0, 0, false, errors.New(i18n.T("media.no_ffprobe"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-show_entries",
		"format=duration:stream=codec_type,width,height:stream_side_data=rotation", "-of", "json", path)
	proc.Hide(cmd)
	raw, rerr := cmd.Output()
	if rerr != nil {
		return 0, 0, 0, false, errors.New(i18n.T("media.video_unreadable"))
	}
	var doc struct {
		Streams []struct {
			Type  string `json:"codec_type"`
			W     int    `json:"width"`
			H     int    `json:"height"`
			Sides []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return 0, 0, 0, false, errors.New(i18n.T("media.video_unreadable"))
	}
	for _, s := range doc.Streams {
		switch {
		case s.Type == "audio":
			hasAudio = true
		case s.Type == "video" && w == 0:
			w, h = s.W, s.H
			for _, d := range s.Sides {
				if r := int(d.Rotation); r == 90 || r == -90 || r == 270 || r == -270 {
					w, h = h, w
				}
			}
		}
	}
	if w == 0 {
		return 0, 0, 0, false, errors.New(i18n.T("media.no_picture_stream"))
	}
	if f, perr := strconv.ParseFloat(doc.Format.Duration, 64); perr == nil {
		dur = time.Duration(f * float64(time.Second))
	}
	return w, h, dur, hasAudio, nil
}
