package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	p := tea.NewProgram(newModel(NewBackend(), NewClipboard()))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "vault-tui:", err)
		os.Exit(1)
	}
}
