package console

import (
	"io"
	"os"
	"testing"
)

func TestSixelFollowsFlushedFrame(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := NewOutput(f)
	a := Picture{ID: 1, X: 2, Y: 0, Cols: 4, Rows: 1, Sixel: "\x1bPq@\x1b\\"}
	b := a
	b.ID, b.Sixel = 2, "\x1bPqA\x1b\\"
	c := b
	c.ID, c.Sixel = 3, "\x1bPqB\x1b\\"
	out.Frame([]Picture{a}, []int{0})
	out.Frame([]Picture{b}, []int{0})
	write := func(s string) {
		t.Helper()
		if n, err := out.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatal(n, err)
		}
	}
	write("\x1b[?25l")
	write("a " + a.Placeholder())
	out.Frame([]Picture{c}, []int{0})
	write("c " + c.Placeholder())
	out.Frame([]Picture{c}, []int{0})
	write("d " + c.Placeholder())
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	draw := func(p Picture) string { return "\x1b7\x1b[1;3H" + p.Sixel + "\x1b8" }
	want := "\x1b[?25la     " + draw(a) + "c     " + draw(c) + "d \x1b[7G"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestOutputStripsUnknownMarkers(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	o := NewOutput(f)
	line := "ab" + Picture{ID: 7, Cols: 3}.Placeholder() + "cd"
	if _, err := o.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	got, _ := os.ReadFile(f.Name())
	if string(got) != "ab   cd" {
		t.Fatalf("%q", got)
	}
}
