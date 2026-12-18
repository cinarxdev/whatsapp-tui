package console

import (
	"reflect"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestParse(t *testing.T) {
	runes := func(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }
	pasted := func(s string) tea.KeyMsg { k := runes(s); k.Paste = true; return k }
	for in, want := range map[string][]tea.Msg{
		"iğ":                            {runes("i"), runes("ğ")},
		"@":                             {runes("@")},
		"👨‍👩‍👧 ":                        {runes("👨‍👩‍👧"), tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}},
		"\r":                            {tea.KeyMsg{Type: tea.KeyEnter}},
		"a\r":                           {runes("a"), tea.KeyMsg{Type: tea.KeyEnter}},
		"\x1bv":                         {tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v"), Alt: true}},
		"\x1b\r":                        {tea.KeyMsg{Type: tea.KeyEnter, Alt: true}},
		"\x1b[A\x1b[B":                  {tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown}},
		"\x1b[1;5C":                     {tea.KeyMsg{Type: tea.KeyCtrlRight}},
		"\x1b[1;2H":                     {tea.KeyMsg{Type: tea.KeyShiftHome}},
		"\x1bOP":                        {tea.KeyMsg{Type: tea.KeyF1}},
		"\x1b[Z":                        {tea.KeyMsg{Type: tea.KeyShiftTab}},
		"\x1b[I\x1b[O":                  {tea.FocusMsg{}, tea.BlurMsg{}},
		"\x1b[200~bir\r\niki\x1b[201~x": {pasted("bir\niki"), runes("x")},
		"bir\riki":                      {pasted("bir\niki")},
		"\x1b[<0;10;5M":                 {tea.MouseMsg{X: 9, Y: 4, Button: tea.MouseButtonLeft}},
		"\x1b[<2;10;5m":                 {tea.MouseMsg{X: 9, Y: 4, Button: tea.MouseButtonRight, Action: tea.MouseActionRelease}},
		"\x1b[<65;1;1M":                 {tea.MouseMsg{Button: tea.MouseButtonWheelDown}},
		"\x1b[<35;3;3M":                 {tea.MouseMsg{X: 2, Y: 2, Button: tea.MouseButtonNone, Action: tea.MouseActionMotion}},
		"\x1b[999x":                     nil,
		"\x1b[?61;4;6;7;14;21;22c":      {Capabilities{Sixel: true}},
		"\x1b[?62;22c":                  {Capabilities{}},
		"\x1b[6;20;10t":                 nil,
	} {
		got, rest := parse(in, false)
		if rest != "" || !reflect.DeepEqual(got, want) {
			t.Errorf("%q\n got %#v rest %q\nwant %#v", in, got, rest, want)
		}
	}
}

func TestParseWaitsForTheRest(t *testing.T) {
	for _, in := range []string{"\x1b", "\x1b[", "\x1b[<0;10", "\x1bO", "\x1b[200~yarım"} {
		if got, rest := parse(in, false); len(got) != 0 || rest != in {
			t.Errorf("%q: got %v rest %q", in, got, rest)
		}
	}
	got, _ := parse("\x1b", true)
	if !reflect.DeepEqual(got, []tea.Msg{tea.KeyMsg{Type: tea.KeyEsc}}) {
		t.Errorf("lone escape: %v", got)
	}
}
