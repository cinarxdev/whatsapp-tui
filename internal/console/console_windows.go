package console

import (
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/windows"
)

func Options() []tea.ProgramOption { return []tea.ProgramOption{tea.WithInput(strings.NewReader(""))} }

func Start(p *tea.Program) (restore func(), err error) {
	in := windows.Handle(os.Stdin.Fd())
	var old uint32
	if err := windows.GetConsoleMode(in, &old); err != nil {
		return nil, err
	}
	if err := windows.SetConsoleMode(in, windows.ENABLE_VIRTUAL_TERMINAL_INPUT|windows.ENABLE_EXTENDED_FLAGS); err != nil {
		return nil, err
	}
	_, _ = os.Stdout.WriteString("\x1b[c")
	chunks := make(chan string)
	go read(in, chunks)
	go dispatch(p, chunks)
	go watchSize(p)
	return func() { _ = windows.SetConsoleMode(in, old) }, nil
}

func read(in windows.Handle, out chan<- string) {
	defer close(out)
	buf := make([]uint16, 4096)
	var half []uint16
	for {
		var n uint32
		if err := windows.ReadConsole(in, &buf[0], uint32(len(buf)), &n, nil); err != nil && err != io.EOF {
			return
		}
		units := append(half, buf[:n]...)
		half = nil
		if l := len(units); l > 0 && units[l-1] >= 0xD800 && units[l-1] < 0xDC00 {
			units, half = units[:l-1], []uint16{units[l-1]}
		}
		if len(units) > 0 {
			out <- string(utf16.Decode(units))
		}
	}
}

func dispatch(p *tea.Program, chunks <-chan string) {
	rest := ""
	for {
		var timeout <-chan time.Time
		if rest != "" {
			d := 40 * time.Millisecond
			if strings.HasPrefix(rest, pasteStart) {
				d = 2 * time.Second
			}
			timeout = time.After(d)
		}
		var msgs []tea.Msg
		select {
		case s, ok := <-chunks:
			if !ok {
				return
			}
			msgs, rest = parse(rest+s, false)
		case <-timeout:
			msgs, rest = parse(rest, true)
		}
		for _, m := range msgs {
			p.Send(m)
		}
	}
}

func watchSize(p *tea.Program) {
	out := windows.Handle(os.Stdout.Fd())
	var last tea.WindowSizeMsg
	for ; ; time.Sleep(120 * time.Millisecond) {
		var info windows.ConsoleScreenBufferInfo
		if windows.GetConsoleScreenBufferInfo(out, &info) != nil {
			return
		}
		size := tea.WindowSizeMsg{Width: int(info.Window.Right-info.Window.Left) + 1, Height: int(info.Window.Bottom-info.Window.Top) + 1}
		if size != last {
			last = size
			p.Send(size)
		}
	}
}
