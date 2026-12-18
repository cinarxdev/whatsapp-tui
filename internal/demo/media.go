package demo

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type files struct{ voice, short, photo, sticker, document, video string }

func makeMedia() (files, error) {
	dir := filepath.Join(os.TempDir(), "whatsapp-tui-demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return files{}, err
	}
	p := func(name string) string { return filepath.Join(dir, name) }
	f := files{voice: p("ses.wav"), short: p("kisa.wav"), photo: p("foto.png"), sticker: p("cikartma.png"), document: p("sunum.pdf"), video: p("klip.mp4")}
	if err := voice(f.voice, 24); err != nil {
		return f, err
	}
	if err := voice(f.short, 3); err != nil {
		return f, err
	}
	if err := picture(f.photo, 640, 400, landscape); err != nil {
		return f, err
	}
	if err := picture(f.sticker, 256, 256, smiley); err != nil {
		return f, err
	}
	if err := os.WriteFile(f.document, []byte("%PDF-1.4 demo"), 0o644); err != nil {
		return f, err
	}
	if _, err := os.Stat(f.video); err != nil {
		err := exec.Command("ffmpeg", "-v", "error", "-y", "-loop", "1", "-i", f.photo,
			"-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
			"-vf", "scale=960:600,zoompan=z='1+0.0012*on':d=192:s=480x300:fps=24", "-frames:v", "192",
			"-shortest", "-pix_fmt", "yuv420p", f.video).Run()
		if err != nil {
			f.video = ""
		}
	}
	return f, nil
}

func sizeOf(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func voice(path string, secs int) error {
	const rate = 8000
	n := rate * secs
	buf := make([]byte, 44+n*2)
	copy(buf, "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+n*2))
	copy(buf[8:], "WAVEfmt ")
	for i, v := range []uint32{16, 1 | 1<<16, rate, rate * 2, 2 | 16<<16} {
		binary.LittleEndian.PutUint32(buf[16+i*4:], v)
	}
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(n*2))
	for i := 0; i < n; i++ {
		t := float64(i) / rate
		loud := math.Pow(math.Abs(math.Sin(t*2.1)*math.Sin(t*5.3+1)*math.Cos(t*0.7)), 0.6)
		binary.LittleEndian.PutUint16(buf[44+i*2:], uint16(int16(60*loud*math.Sin(2*math.Pi*180*t))))
	}
	return os.WriteFile(path, buf, 0o644)
}

func picture(path string, w, h int, at func(x, y float64) color.RGBA) error {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, at(float64(x)/float64(w), float64(y)/float64(h)))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	t = math.Max(0, math.Min(1, t))
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

func landscape(x, y float64) color.RGBA {
	sky := mix(color.RGBA{58, 92, 140, 255}, color.RGBA{244, 178, 110, 255}, y*1.7)
	if math.Hypot((x-0.68)*1.6, y-0.46) < 0.09 {
		sky = color.RGBA{255, 236, 190, 255}
	}
	far := 0.56 + 0.07*math.Sin(x*7) + 0.03*math.Sin(x*17)
	near := 0.74 + 0.05*math.Sin(x*5+2)
	switch {
	case y > near:
		return mix(color.RGBA{38, 66, 52, 255}, color.RGBA{16, 30, 26, 255}, (y-near)*4)
	case y > far:
		return mix(color.RGBA{92, 98, 128, 255}, color.RGBA{56, 78, 92, 255}, (y-far)*5)
	}
	return sky
}

func smiley(x, y float64) color.RGBA {
	d := math.Hypot(x-0.5, y-0.5)
	switch {
	case d > 0.46:
		return color.RGBA{}
	case math.Hypot(x-0.36, y-0.4) < 0.06 || math.Hypot(x-0.64, y-0.4) < 0.06:
		return color.RGBA{50, 36, 20, 255}
	case y > 0.56 && math.Abs(math.Hypot(x-0.5, y-0.5)-0.27) < 0.035:
		return color.RGBA{50, 36, 20, 255}
	}
	return color.RGBA{255, 205, 70, 255}
}

func avatar(jid string, full bool) (string, error) {
	var h uint32
	for _, c := range jid {
		h = h*31 + uint32(c)
	}
	size := 96
	if full {
		size = 480
	}
	path := filepath.Join(os.TempDir(), "whatsapp-tui-demo", fmt.Sprintf("avatar-%d-%d.png", h, size))
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	bg := []color.RGBA{{92, 140, 170, 255}, {196, 132, 96, 255}, {120, 160, 110, 255}, {150, 120, 180, 255}, {200, 170, 90, 255}}[h%5]
	skin := []color.RGBA{{241, 200, 170, 255}, {214, 160, 120, 255}, {160, 110, 80, 255}}[h/5%3]
	hair := []color.RGBA{{40, 30, 25, 255}, {120, 70, 40, 255}, {220, 190, 120, 255}}[h/15%3]
	err := picture(path, size, size, func(x, y float64) color.RGBA {
		head := math.Hypot((x-0.5)*1.15, y-0.42)
		switch {
		case y > 0.78 && math.Abs(x-0.5) < 0.38:
			return mix(bg, color.RGBA{30, 30, 40, 255}, 0.6)
		case head < 0.2 && y < 0.33:
			return hair
		case head < 0.2:
			return skin
		case y > 0.6 && y < 0.8 && math.Abs(x-0.5) < 0.08:
			return skin
		}
		return mix(bg, color.RGBA{255, 255, 255, 255}, y*0.15)
	})
	return path, err
}

func outgoing(f wacli.OutgoingFile) (wacli.Message, error) {
	info, err := media.Describe(f.Path)
	if err != nil {
		return wacli.Message{}, err
	}
	kind := info.Kind
	if f.AsDocument {
		kind = wacli.MediaDocument
	}
	return wacli.Message{ChatJID: f.To, Text: f.Caption, MediaType: kind, Filename: info.Name, Size: info.Size, LocalPath: f.Path}, nil
}
