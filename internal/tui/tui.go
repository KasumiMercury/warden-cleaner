package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/KasumiMercury/warden-cleaner/internal/dedup"
	"github.com/KasumiMercury/warden-cleaner/internal/vault"
)

type screen int

const (
	screenList screen = iota
	screenDetail
	screenConfirm
	screenRunning
	screenDone
)

type target struct {
	group int
	item  vault.Item
}

type trashedMsg struct{ err error }

type Model struct {
	src      vault.Source
	res      dedup.Result
	keep     []int
	screen   screen
	cursor   int
	detail   int
	scroll   int
	height   int
	plan     []target
	done     int
	failures []string
}

var (
	selected = lipgloss.NewStyle().Reverse(true)
	dim      = lipgloss.NewStyle().Faint(true)
	warn     = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	bad      = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

func New(src vault.Source, res dedup.Result) Model {
	keep := make([]int, len(res.Groups))
	for i, g := range res.Groups {
		keep[i] = -1
		if g.Auto {
			keep[i] = g.Suggested
		}
	}
	return Model{src: src, res: res, keep: keep, height: 24}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
		return m, nil
	case trashedMsg:
		if msg.err != nil {
			t := m.plan[m.done]
			m.failures = append(m.failures, fmt.Sprintf("%s (%s): %v", t.item.Name, t.item.ID, msg.err))
		}
		m.done++
		if m.done == len(m.plan) {
			m.screen = screenDone
			return m, nil
		}
		return m, m.trashNext()
	case tea.KeyPressMsg:
		return m.key(msg.String())
	}
	return m, nil
}

func (m Model) key(k string) (tea.Model, tea.Cmd) {
	if k == "ctrl+c" && m.screen != screenRunning {
		return m, tea.Quit
	}
	switch m.screen {
	case screenList:
		switch k {
		case "q":
			return m, tea.Quit
		case "up", "k":
			m.cursor = max(m.cursor-1, 0)
		case "down", "j":
			m.cursor = min(m.cursor+1, len(m.res.Groups)-1)
		case "enter":
			if len(m.res.Groups) > 0 {
				m.screen, m.detail = screenDetail, max(m.keep[m.cursor], 0)
			}
		case "x":
			m.plan = m.buildPlan()
			m.screen, m.scroll = screenConfirm, 0
		}
	case screenDetail:
		g := m.res.Groups[m.cursor]
		switch k {
		case "up", "k":
			m.detail = max(m.detail-1, 0)
		case "down", "j":
			m.detail = min(m.detail+1, len(g.Entries)-1)
		case "enter", "space":
			m.keep[m.cursor] = m.detail
		case "s":
			m.keep[m.cursor] = -1
		case "esc", "backspace", "q":
			m.screen = screenList
		}
	case screenConfirm:
		switch k {
		case "y":
			if len(m.plan) == 0 {
				return m, nil
			}
			m.screen = screenRunning
			return m, m.trashNext()
		case "n", "esc", "q":
			m.screen = screenList
		case "up", "k":
			m.scroll = max(m.scroll-1, 0)
		case "down", "j":
			m.scroll = min(m.scroll+1, max(len(m.plan)-1, 0))
		}
	case screenDone:
		if k == "q" || k == "enter" {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m Model) buildPlan() []target {
	var p []target
	for gi, g := range m.res.Groups {
		if m.keep[gi] < 0 {
			continue
		}
		for i, e := range g.Entries {
			if i != m.keep[gi] {
				p = append(p, target{gi, e.Item})
			}
		}
	}
	return p
}

func (m Model) trashNext() tea.Cmd {
	id := m.plan[m.done].item.ID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return trashedMsg{m.src.Trash(ctx, id)}
	}
}

func (m Model) View() tea.View {
	var s string
	switch m.screen {
	case screenList:
		s = m.viewList()
	case screenDetail:
		s = m.viewDetail()
	case screenConfirm:
		s = m.viewConfirm()
	case screenRunning:
		s = fmt.Sprintf("Moving to trash... %d/%d\n", m.done, len(m.plan))
	case screenDone:
		s = fmt.Sprintf("Moved %d/%d items to trash.\n", len(m.plan)-len(m.failures), len(m.plan))
		for _, f := range m.failures {
			s += bad.Render("failed: "+f) + "\n"
		}
		s += dim.Render("\nq: quit")
	}
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}

func window(cursor, n, height int) (int, int) {
	height = max(height, 1)
	start := max(min(cursor-height/2, n-height), 0)
	return start, min(start+height, n)
}

func (m Model) viewList() string {
	var b strings.Builder
	auto, manual, chosen := 0, 0, 0
	for i, g := range m.res.Groups {
		if g.Auto {
			auto++
		} else {
			manual++
		}
		if m.keep[i] >= 0 {
			chosen++
		}
	}
	fmt.Fprintf(&b, "Duplicate groups: %d (auto %d, review %d)  keep chosen: %d  excluded: %d  no URI: %d\n\n",
		len(m.res.Groups), auto, manual, chosen, m.res.Excluded, m.res.NoURI)
	if len(m.res.Groups) == 0 {
		b.WriteString("No duplicates found.\n")
	}
	start, end := window(m.cursor, len(m.res.Groups), m.height-5)
	for i := start; i < end; i++ {
		g := m.res.Groups[i]
		tag := warn.Render("[review]")
		if g.Auto {
			tag = "[auto]  "
		}
		state := dim.Render("skip")
		if m.keep[i] >= 0 {
			state = "keep " + g.Entries[m.keep[i]].Item.Name
		}
		line := fmt.Sprintf("%s %-30s %-25s x%d  %s", tag, trunc(g.Host, 30), trunc(g.Username, 25), len(g.Entries), state)
		if i == m.cursor {
			line = selected.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString(dim.Render("\n↑/↓: move  enter: open  x: review & run  q: quit"))
	return b.String()
}

func (m Model) viewDetail() string {
	g := m.res.Groups[m.cursor]
	var b strings.Builder
	fmt.Fprintf(&b, "%s / %s\n", g.Host, g.Username)
	reason := g.Reason
	if g.Suggested >= 0 {
		reason += fmt.Sprintf("; suggested: #%d", g.Suggested+1)
	}
	b.WriteString(dim.Render(reason) + "\n\n")
	for i, e := range g.Entries {
		mark := "  "
		if m.keep[m.cursor] == i {
			mark = "● "
		}
		it := e.Item
		var uris []string
		for _, u := range it.Login.URIs {
			if u.URI != nil {
				uris = append(uris, *u.URI)
			}
		}
		line := fmt.Sprintf("%s#%d %-25s pw:%c  %-11s created %s  edited +%s  history %d",
			mark, i+1, trunc(it.Name, 25), 'A'+rune(e.PwGroup), e.Signal,
			it.CreationDate.Local().Format("2006-01-02 15:04"), it.RevisionDate.Sub(it.CreationDate).Round(time.Second),
			len(it.PasswordHistory))
		if i == m.detail {
			line = selected.Render(line)
		}
		b.WriteString(line + "\n")
		b.WriteString(dim.Render("      "+strings.Join(uris, " ")) + "\n")
	}
	b.WriteString(dim.Render("\n↑/↓: move  enter: keep this one  s: skip group  esc: back"))
	return b.String()
}

func (m Model) viewConfirm() string {
	var b strings.Builder
	if len(m.plan) == 0 {
		b.WriteString("Nothing to move to trash. Choose an item to keep in some groups first.\n")
		b.WriteString(dim.Render("\nesc: back"))
		return b.String()
	}
	fmt.Fprintf(&b, "These %d items will be moved to trash (not permanently deleted):\n\n", len(m.plan))
	start, end := window(m.scroll, len(m.plan), m.height-6)
	if start > 0 {
		b.WriteString(dim.Render(fmt.Sprintf("  ... %d above", start)) + "\n")
	}
	for _, t := range m.plan[start:end] {
		fmt.Fprintf(&b, "  %-30s %-25s %s\n", trunc(m.res.Groups[t.group].Host, 30), trunc(t.item.Name, 25), dim.Render(t.item.ID))
	}
	if end < len(m.plan) {
		b.WriteString(dim.Render(fmt.Sprintf("  ... %d below", len(m.plan)-end)) + "\n")
	}
	b.WriteString(warn.Render("\n↑/↓: scroll  y: run  n: back"))
	return b.String()
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
