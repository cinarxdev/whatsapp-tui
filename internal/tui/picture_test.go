package tui

import "testing"

func TestPicturesFollowTheFrame(t *testing.T) {
	s := newScreen(40, 10, "#000000")
	view := rect{0, 0, 40, 10}
	s.image(rect{2, 2, 4, 2}, view, "A")
	s.image(rect{2, 8, 4, 2}, view, "B")
	s.image(rect{38, 1, 4, 2}, view, "C")
	s.image(rect{10, 2, 4, 2}, view, "")
	if len(s.images) != 1 || s.images[0].sixel != "A" {
		t.Fatalf("placed %+v", s.images)
	}
	s.put(3, 3, "x", "#ffffff", "#000000", false)
	if len(s.images) != 0 {
		t.Fatal("text drawn over a picture must remove it")
	}
	s.image(rect{2, 2, 4, 2}, view, "A")
	s.layer = 1
	s.image(rect{20, 2, 4, 2}, view, "P")
	s.fill(rect{0, 0, 40, 10}, "#000000")
	if len(s.images) != 0 {
		t.Fatalf("a panel's own fill covers its layer and the ones below: %+v", s.images)
	}
}

func TestPublishPicturesReportsChangedRows(t *testing.T) {
	m, _ := create(t, 3)
	var got [][]int
	m.SetPictureSink(func(_ []Picture, changed []int) { got = append(got, changed) })
	m.invalidate()
	m.View()
	m.invalidate()
	m.View()
	if len(got) != 2 || len(got[0]) != m.h || len(got[1]) != 0 {
		t.Fatalf("first frame must mark every row, an identical one none: %v", got)
	}
}
