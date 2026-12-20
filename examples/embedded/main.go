// Embedded example shows how to embed the picker as a sub-model inside your
// own Bubble Tea program, rather than using the standalone Pick* API.
//
// The parent owns the tea.Program. It forwards messages to the picker, keeps
// the finder.Model that Update returns, renders the picker's View string in its
// own tea.View (with the alternate screen), and watches for finder.DoneMsg to
// learn the result.
//
// Usage:
//
//	go run ./examples/embedded
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	finder "github.com/rummage-dev/rummage"
)

type model struct {
	picker   finder.Model
	picking  bool
	selected string
	canceled bool
}

func initialModel() model {
	return model{
		picker: finder.New(
			finder.WithMode(finder.ModeFile),
			finder.WithTitle("Pick a file (embedded)"),
			finder.WithPreview(true),
		),
		picking: true,
	}
}

func (m model) Init() tea.Cmd {
	return m.picker.Init()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Let the parent always quit on ctrl+c, even while the picker is active.
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// React to the picker finishing.
	if done, ok := msg.(finder.DoneMsg); ok {
		m.picking = false
		switch done.State {
		case finder.StateSelected:
			if len(done.Paths) > 0 {
				m.selected = done.Paths[0]
			}
		case finder.StateCancelled:
			m.canceled = true
		}
		return m, tea.Quit
	}

	if m.picking {
		var cmd tea.Cmd
		m.picker, cmd = m.picker.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m model) View() tea.View {
	var v tea.View
	if m.picking {
		v.SetContent(m.picker.View())
	}
	v.AltScreen = true
	return v
}

func main() {
	p := tea.NewProgram(initialModel())
	final, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	res := final.(model)
	switch {
	case res.canceled:
		fmt.Println("Cancelled.")
	case res.selected != "":
		fmt.Println("Selected:", finder.SanitizeText(res.selected))
	default:
		fmt.Println("Nothing selected.")
	}
}
