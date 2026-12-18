package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func make1(t *testing.T, name string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	t.Setenv("SDL_AUDIODRIVER", "dummy")
	p := filepath.Join(t.TempDir(), name)
	if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-y"}, args...), p)...).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return p
}

func TestPlayerPauseSeekSpeed(t *testing.T) {
	p := make1(t, "a.ogg", "-f", "lavfi", "-i", "sine=frequency=200:duration=4,volume=0.001", "-c:a", "libopus")
	info, err := ProbeAudio(context.Background(), p, 20)
	if err != nil || len(info.Wave) != 20 || info.Duration < 3900*time.Millisecond || info.Duration > 4200*time.Millisecond {
		t.Fatalf("probe %v %+v", err, info.Duration)
	}
	pl := NewPlayer()
	defer pl.Stop()
	if err := pl.Play(p, info.Duration); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	_ = pl.Toggle()
	at := pl.State()
	time.Sleep(300 * time.Millisecond)
	if st := pl.State(); st.Playing || st.Position != at.Position || st.Position < 400*time.Millisecond {
		t.Fatalf("pause: %+v", st)
	}
	_ = pl.Seek(2 * time.Second)
	_ = pl.SetSpeed(2)
	_ = pl.Toggle()
	deadline := time.Now().Add(4 * time.Second)
	for !pl.State().Finished {
		if time.Now().After(deadline) {
			t.Fatalf("never finished: %+v", pl.State())
		}
		time.Sleep(30 * time.Millisecond)
	}
	_ = pl.Toggle()
	if st := pl.State(); !st.Playing || st.Position > time.Second {
		t.Fatalf("replay: %+v", st)
	}
}

func TestVideoFramesAndSilentClock(t *testing.T) {
	p := make1(t, "v.mp4", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=15:duration=2", "-pix_fmt", "yuv420p")
	v, err := StartVideo(p, 40, 20, false)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Stop()
	var fr Frame
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if fr = v.Frame(); fr.Cols > 0 {
			break
		}
	}
	if fr.Cols != 40 || fr.Rows > 20 || fr.Rows < 10 {
		t.Fatalf("frame %dx%d", fr.Cols, fr.Rows)
	}
	for _, l := range strings.Split(fr.Text, "\n") {
		if lipgloss.Width(l) != fr.Cols {
			t.Fatalf("line width %d", lipgloss.Width(l))
		}
	}
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline) && !v.State().Finished; time.Sleep(100 * time.Millisecond) {
	}
	if st := v.State(); !st.Finished {
		t.Fatalf("no audio track must still finish: %+v", st)
	}
}

func TestRenderImageFits(t *testing.T) {
	p := make1(t, "i.png", "-f", "lavfi", "-i", "color=c=red:s=30x900", "-frames:v", "1")
	fr, err := RenderImage(p, 44, 14, "#101413")
	if err != nil || fr.Rows > 14 || fr.Cols < 1 {
		t.Fatalf("%v %+v", err, fr)
	}
}

func TestDroppedFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "bir iki.png"), filepath.Join(dir, "b.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for in, want := range map[string]int{
		a:                         1,
		`"` + a + `"`:             1,
		`"` + a + `" ` + b:        2,
		a + " bu nasıl":           0,
		"merhaba":                 0,
		"b.txt":                   0,
		dir:                       0,
		"":                        0,
		filepath.Join(dir, "yok"): 0,
	} {
		if got := DroppedFiles(in); len(got) != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

func TestOpenURLRejectsOtherSchemes(t *testing.T) {
	for _, u := range []string{"file:///C:/x.exe", "javascript:alert(1)", "ms-settings:", "https://", "calc.exe"} {
		if OpenURL(u) == nil {
			t.Errorf("%s was opened", u)
		}
	}
}

func TestSixelShape(t *testing.T) {
	p := make1(t, "s.png", "-f", "lavfi", "-i", "testsrc2=size=320x320", "-frames:v", "1")
	EnableSixel()
	defer sixelOn.Store(false)
	f, err := RenderImage(p, 4, 2, "#101413")
	if err != nil || f.Cols != 4 || f.Rows != 2 {
		t.Fatalf("%v %dx%d", err, f.Cols, f.Rows)
	}
	if !strings.HasPrefix(f.Sixel, "\x1bP0;1;0q\"1;1;40;40") || !strings.HasSuffix(f.Sixel, "\x1b\\") {
		t.Fatalf("sixel header %q", f.Sixel[:min(30, len(f.Sixel))])
	}
	if bands := strings.Count(f.Sixel, "-"); bands != 7 {
		t.Fatalf("bands %d", bands)
	}
	big, _ := RenderImage(p, 44, 14, "#101413")
	t.Logf("44x14 sixel %d KB", len(big.Sixel)/1024)
}
