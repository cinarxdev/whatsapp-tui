package console

import (
	"bytes"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type Picture struct {
	ID               uint64
	X, Y, Cols, Rows int
	Sixel            string
}

const picturePrefix = "\x1b]watui;"

func (p Picture) Placeholder() string {
	return picturePrefix + strconv.FormatUint(p.ID, 10) + "\a" + strings.Repeat(" ", p.Cols)
}

type placement struct {
	Picture
	shown bool
}

type Output struct {
	*os.File

	mu                sync.Mutex
	current, previous map[uint64]*placement
}

func NewOutput(f *os.File) *Output { return &Output{File: f} }

func (o *Output) Frame(pictures []Picture, _ []int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.previous = o.current
	if len(pictures) == 0 {
		o.current = nil
		return
	}
	o.current = make(map[uint64]*placement, len(pictures))
	for _, p := range pictures {
		q := o.previous[p.ID]
		if q == nil {
			q = &placement{Picture: p}
		}
		o.current[p.ID] = q
	}
}

func (o *Output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !bytes.Contains(p, []byte(picturePrefix)) {
		return o.File.Write(p)
	}
	var buf bytes.Buffer
	buf.Grow(len(p))
	var draw []*placement
	rest := p
	for {
		before, after, found := bytes.Cut(rest, []byte(picturePrefix))
		buf.Write(before)
		if !found {
			break
		}
		key, tail, ok := bytes.Cut(after, []byte("\a"))
		if !ok {
			buf.Write(after)
			break
		}
		rest = tail
		id, _ := strconv.ParseUint(string(key), 10, 64)
		pic := o.current[id]
		if pic == nil {
			pic = o.previous[id]
		}
		if pic == nil || len(rest) < pic.Cols || len(bytes.Trim(rest[:pic.Cols], " ")) != 0 {
			continue
		}
		if pic.shown {
			buf.WriteString("\x1b[" + strconv.Itoa(pic.X+pic.Cols+1) + "G")
			rest = rest[pic.Cols:]
		} else if !slices.Contains(draw, pic) {
			draw = append(draw, pic)
		}
	}
	if len(draw) > 0 {
		buf.WriteString("\x1b7")
		for _, pic := range draw {
			buf.WriteString("\x1b[" + strconv.Itoa(pic.Y+1) + ";" + strconv.Itoa(pic.X+1) + "H")
			buf.WriteString(pic.Sixel)
		}
		buf.WriteString("\x1b8")
	}
	if _, err := o.File.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	for _, pic := range draw {
		pic.shown = true
	}
	return len(p), nil
}
