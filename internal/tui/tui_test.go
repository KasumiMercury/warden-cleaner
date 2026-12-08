package tui

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/KasumiMercury/warden-cleaner/internal/dedup"
	"github.com/KasumiMercury/warden-cleaner/internal/vault"
)

type fakeSource struct{ trashed []string }

func (f *fakeSource) List(context.Context) ([]vault.Item, error) { return nil, nil }
func (f *fakeSource) Trash(_ context.Context, id string) error {
	f.trashed = append(f.trashed, id)
	return nil
}

func item(id, pw string) vault.Item {
	u, user := "example.com", "u"
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return vault.Item{ID: id, Type: vault.TypeLogin, CreationDate: t0, RevisionDate: t0,
		Login: &vault.Login{URIs: []vault.URI{{URI: &u}}, Username: &user, Password: &pw}}
}

var keys = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter},
	"esc":   {Code: tea.KeyEscape},
	"space": {Code: tea.KeySpace, Text: " "},
	"down":  {Code: tea.KeyDown},
	"up":    {Code: tea.KeyUp},
	"x":     {Code: 'x', Text: "x"},
	"y":     {Code: 'y', Text: "y"},
	"n":     {Code: 'n', Text: "n"},
	"s":     {Code: 's', Text: "s"},
}

func press(m tea.Model, names ...string) tea.Model {
	for _, name := range names {
		var cmd tea.Cmd
		m, cmd = m.Update(keys[name])
		for cmd != nil {
			msg := cmd()
			if _, ok := msg.(trashedMsg); !ok {
				break
			}
			m, cmd = m.Update(msg)
		}
	}
	return m
}

func TestReviewGroupIsSkippedUntilChosen(t *testing.T) {
	src := &fakeSource{}
	res := dedup.Find([]vault.Item{item("a", "old"), item("b", "new")}, 5*time.Second)
	m := press(New(src, res), "x", "y")
	if len(src.trashed) != 0 {
		t.Fatalf("trashed without a choice: %v", src.trashed)
	}
	m = press(m, "n", "enter", "down", "space", "up", "s", "esc", "x", "y")
	if len(src.trashed) != 0 {
		t.Fatalf("trashed after skip: %v", src.trashed)
	}
	m = press(m, "n", "enter", "down", "enter", "esc", "x", "y")
	if len(src.trashed) != 1 || src.trashed[0] != "a" || m.(Model).screen != screenDone {
		t.Fatalf("trashed=%v screen=%v", src.trashed, m.(Model).screen)
	}
}
