package finder

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rummage-dev/rummage/internal/core"
)

func TestProgramViewUsesAltScreen(t *testing.T) {
	opts := DefaultOptions()
	WithFS(fstest.MapFS{"a.txt": {}})(&opts)
	m := NewModel(opts)
	m, _ = m.Update(m.Init()())

	v := program{m: m}.View()
	if !v.AltScreen {
		t.Error("expected the standalone program to use the alternate screen")
	}
	if v.Content != m.View() {
		t.Errorf("program view content differs from the model view:\n%q\n%q", v.Content, m.View())
	}
}

// TestProgramRunsCommands runs the standalone wrapper in a Bubble Tea program
// and checks that the directory read and the preview, which are both commands,
// reach the model through it.
func TestProgramRunsCommands(t *testing.T) {
	opts := DefaultOptions()
	WithFS(fstest.MapFS{"a.txt": {Data: []byte("PREVIEW_BODY")}})(&opts)
	opts.Preview = true

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var p *tea.Program
	var once sync.Once
	p = tea.NewProgram(program{m: NewModel(opts)},
		tea.WithContext(ctx),
		tea.WithInput(nil),
		tea.WithOutput(io.Discard),
		tea.WithWindowSize(120, 40),
		tea.WithFilter(func(cur tea.Model, msg tea.Msg) tea.Msg {
			// Select once the latest preview arrives (an older one is dropped
			// and leaves the body unshown); the key is processed after this
			// message.
			if pm, ok := msg.(core.PreviewLoaded); ok {
				if next, _ := cur.(program).m.Update(pm); strings.Contains(next.View(), "PREVIEW_BODY") {
					once.Do(func() { go p.Send(tea.KeyPressMsg{Code: tea.KeyEnter}) })
				}
			}
			return msg
		}),
	)
	final, err := p.Run()
	if err != nil {
		t.Fatalf("program: %v", err)
	}

	fm := final.(program).m
	if got := fm.SelectedPaths(); len(got) != 1 || got[0] != "a.txt" {
		t.Errorf("SelectedPaths = %v, want [a.txt]", got)
	}
	if p := fm.core.Frame().Preview; p == nil || !strings.Contains(p.Text.String(), "PREVIEW_BODY") {
		t.Errorf("preview %+v was not delivered to the model", p)
	}
}
