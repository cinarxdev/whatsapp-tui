//go:build !windows

package console

import (
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func Options() []tea.ProgramOption { return nil }

func Start(p *tea.Program) (func(), error) {
	if sixelTerminal() {
		go p.Send(Capabilities{Sixel: true})
	}
	return func() {}, nil
}

func sixelTerminal() bool {
	if v := os.Getenv("WHATSAPP_TUI_SIXEL"); v != "" {
		return v == "1"
	}
	term, program := os.Getenv("TERM"), os.Getenv("TERM_PROGRAM")
	return strings.HasPrefix(term, "foot") || strings.Contains(term, "mlterm") ||
		program == "WezTerm" || program == "iTerm.app" || os.Getenv("KONSOLE_VERSION") != ""
}
