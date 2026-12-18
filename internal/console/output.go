package console

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

type Picture struct {
	X, Y, Rows int
	Sixel      string
}

type Output struct {
	*os.File

	mu      sync.Mutex
	current []Picture
	dirty   map[int]bool
	shown   map[Picture]bool
}

func NewOutput(f *os.File) *Output { return &Output{File: f, dirty: map[int]bool{}} }

func (o *Output) Frame(pictures []Picture, changed []int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.current = pictures
	for _, y := range changed {
		o.dirty[y] = true
	}
}

func (o *Output) Write(p []byte) (int, error) {
	n, err := o.File.Write(p)
	if err != nil {
		return n, err
	}
	o.mu.Lock()
	var sb strings.Builder
	shown := make(map[Picture]bool, len(o.current))
	for _, pic := range o.current {
		redraw := !o.shown[pic]
		for y := pic.Y; y < pic.Y+pic.Rows && !redraw; y++ {
			redraw = o.dirty[y]
		}
		if redraw {
			sb.WriteString("\x1b[" + strconv.Itoa(pic.Y+1) + ";" + strconv.Itoa(pic.X+1) + "H")
			sb.WriteString(pic.Sixel)
		}
		shown[pic] = true
	}
	o.shown = shown
	clear(o.dirty)
	o.mu.Unlock()
	if sb.Len() > 0 {
		_, err = o.File.WriteString("\x1b7" + sb.String() + "\x1b8")
	}
	return n, err
}
