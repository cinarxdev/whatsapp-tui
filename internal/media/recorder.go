package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type Recorder struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	path    string
	started time.Time
	done    chan struct{}

	mu     sync.Mutex
	levels []float64
}

var dshowAudio = regexp.MustCompile(`"([^"]+)" \(audio\)`)

func Microphones(ctx context.Context) ([]string, error) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			return nil, errors.New(i18n.T("media.no_ffmpeg"))
		}
		return []string{"default"}, nil
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, errors.New(i18n.T("media.no_ffmpeg"))
	}
	cmd := exec.CommandContext(ctx, bin, "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy")
	proc.Hide(cmd)
	out, _ := cmd.CombinedOutput()
	var names []string
	for _, m := range dshowAudio.FindAllStringSubmatch(string(out), -1) {
		names = append(names, m[1])
	}
	return names, nil
}

func StartRecording(ctx context.Context) (*Recorder, error) {
	mics, err := Microphones(ctx)
	if err != nil {
		return nil, err
	}
	if len(mics) == 0 {
		return nil, errors.New(i18n.T("media.no_mic"))
	}
	bin, _ := exec.LookPath("ffmpeg")
	path := filepath.Join(os.TempDir(), fmt.Sprintf("whatsapp-tui-ses-%d.ogg", time.Now().UnixMilli()))
	input := []string{"-f", "dshow", "-audio_buffer_size", "50", "-i", "audio=" + mics[0]}
	switch runtime.GOOS {
	case "darwin":
		input = []string{"-f", "avfoundation", "-i", ":0"}
	case "linux":
		input = []string{"-f", "pulse", "-i", "default"}
	}
	cmd := exec.Command(bin, append(append([]string{"-hide_banner", "-loglevel", "error", "-y"}, input...),
		"-af", "astats=metadata=1:reset=3,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=-:direct=1",
		"-ac", "1", "-ar", "48000", "-c:a", "libopus", "-b:a", "24k", "-application", "voip", path)...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := proc.Start(cmd); err != nil {
		return nil, err
	}
	r := &Recorder{cmd: cmd, stdin: stdin, path: path, started: time.Now(), done: make(chan struct{})}
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			_, v, ok := strings.Cut(sc.Text(), "RMS_level=")
			if !ok {
				continue
			}
			db, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsInf(db, 0) || math.IsNaN(db) {
				db = -60
			}
			r.mu.Lock()
			r.levels = append(r.levels, math.Max(0, math.Min(1, (db+55)/45)))
			r.mu.Unlock()
		}
		_ = cmd.Wait()
		close(r.done)
	}()
	return r, nil
}

func (r *Recorder) Elapsed() time.Duration { return time.Since(r.started) }

func (r *Recorder) Levels(n int) []float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	const step = 4
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		at := len(r.levels)/step - n + i
		if at < 0 {
			continue
		}
		for j := at * step; j < (at+1)*step && j < len(r.levels); j++ {
			out[i] = math.Max(out[i], r.levels[j])
		}
	}
	return out
}

func (r *Recorder) Stop() (string, error) {
	_, _ = io.WriteString(r.stdin, "q")
	_ = r.stdin.Close()
	select {
	case <-r.done:
	case <-time.After(4 * time.Second):
		_ = r.cmd.Process.Kill()
		<-r.done
	}
	if st, err := os.Stat(r.path); err != nil || st.Size() < 200 {
		return "", errors.New(i18n.T("media.record_failed"))
	}
	return r.path, nil
}

func (r *Recorder) Cancel() {
	_ = r.cmd.Process.Kill()
	<-r.done
	_ = os.Remove(r.path)
}
