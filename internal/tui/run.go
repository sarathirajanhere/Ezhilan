package tui

import (
	"ezhilan/internal/providers"

	tea "github.com/charmbracelet/bubbletea"
)

// Run starts the Ezhilan TUI with the given provider.
// If sessionID is non-empty, it resumes that existing session.
func Run(p providers.Provider, sessionID string) error {
	m := initialModel(p, sessionID)
	program := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		return err
	}
	return nil
}
