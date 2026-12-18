package media

import (
	"image"
	"image/color/palette"
	"image/draw"
	"strconv"
	"strings"
	"sync/atomic"

	xdraw "golang.org/x/image/draw"
)

const sixelCellW, sixelCellH = 10, 20

var sixelOn atomic.Bool

func EnableSixel() { sixelOn.Store(true) }

func DisableSixel() { sixelOn.Store(false) }

func SixelEnabled() bool { return sixelOn.Load() }

func sixel(img image.Image, cols, rows int, bg [3]byte) string {
	w, h := cols*sixelCellW, rows*sixelCellH
	flat := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(flat.Pix); i += 4 {
		flat.Pix[i], flat.Pix[i+1], flat.Pix[i+2], flat.Pix[i+3] = bg[0], bg[1], bg[2], 255
	}
	xdraw.CatmullRom.Scale(flat, flat.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	p := image.NewPaletted(flat.Bounds(), palette.Plan9)
	draw.FloydSteinberg.Draw(p, p.Bounds(), flat, image.Point{})
	return encodeSixel(p)
}

func encodeSixel(p *image.Paletted) string {
	w, h := p.Rect.Dx(), p.Rect.Dy()
	var sb strings.Builder
	sb.Grow(w * h / 2)
	sb.WriteString("\x1bP0;1;0q\"1;1;")
	sb.WriteString(strconv.Itoa(w))
	sb.WriteByte(';')
	sb.WriteString(strconv.Itoa(h))
	used := make([]bool, len(p.Palette))
	for _, c := range p.Pix {
		used[c] = true
	}
	for i, ok := range used {
		if !ok {
			continue
		}
		r, g, b, _ := p.Palette[i].RGBA()
		sb.WriteString("#" + strconv.Itoa(i) + ";2;" + strconv.Itoa(int(r*100/0xffff)) + ";" + strconv.Itoa(int(g*100/0xffff)) + ";" + strconv.Itoa(int(b*100/0xffff)))
	}
	bits := make([]byte, w)
	for top := 0; top < h; top += 6 {
		present := make([]bool, len(p.Palette))
		for y := top; y < min(top+6, h); y++ {
			for _, c := range p.Pix[y*p.Stride : y*p.Stride+w] {
				present[c] = true
			}
		}
		first := true
		for c, ok := range present {
			if !ok {
				continue
			}
			for x := range bits {
				bits[x] = 0
			}
			for y := top; y < min(top+6, h); y++ {
				row := p.Pix[y*p.Stride:]
				for x := 0; x < w; x++ {
					if int(row[x]) == c {
						bits[x] |= 1 << (y - top)
					}
				}
			}
			if !first {
				sb.WriteByte('$')
			}
			first = false
			sb.WriteString("#" + strconv.Itoa(c))
			for x := 0; x < w; {
				run := 1
				for x+run < w && bits[x+run] == bits[x] {
					run++
				}
				ch := byte(63 + bits[x])
				if run > 3 {
					sb.WriteString("!" + strconv.Itoa(run))
					sb.WriteByte(ch)
				} else {
					for range run {
						sb.WriteByte(ch)
					}
				}
				x += run
			}
		}
		sb.WriteByte('-')
	}
	sb.WriteString("\x1b\\")
	return sb.String()
}
