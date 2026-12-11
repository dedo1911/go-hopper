package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// fit truncates or pads s (which may contain ANSI codes) to exactly w cells.
func fit(s string, w int) string {
	sw := ansi.StringWidth(s)
	if sw > w {
		return ansi.Truncate(s, w, "…")
	}
	return s + strings.Repeat(" ", w-sw)
}

// box draws content inside a rounded border of exactly w x h cells.
func box(content []string, w, h int, title string, focused bool) []string {
	bc := lipgloss.NewStyle().Foreground(colBorder)
	tc := styleDim
	if focused {
		bc = lipgloss.NewStyle().Foreground(colAccent)
		tc = styleTitle
	}
	inner := max(w-2, 0)
	top := "─"
	if title != "" {
		title = ansi.Truncate(" "+title+" ", max(inner-2, 0), "…")
		top += tc.Render(title)
	}
	top += bc.Render(strings.Repeat("─", max(inner-1-ansi.StringWidth(title), 0)))
	out := make([]string, 0, h)
	out = append(out, bc.Render("╭")+bc.Render(top[:len("─")])+top[len("─"):]+bc.Render("╮"))
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		out = append(out, bc.Render("│")+fit(line, inner)+bc.Render("│"))
	}
	out = append(out, bc.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return out
}

func (m *Model) sidebarLines(w, h int) []string {
	inner := w - 2
	var lines []string
	if m.filtering || m.filter.Value() != "" {
		m.filter.Width = max(inner-3, 1)
		lines = append(lines, m.filter.View())
	} else {
		lines = append(lines, styleDim.Render("/ filter"))
	}
	lines = append(lines, styleDim.Render(strings.Repeat("─", inner)))

	listH := h - 2 - len(lines)
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+listH {
		m.offset = m.cursor - listH + 1
	}
	if len(m.visible) == 0 {
		if len(m.hosts) == 0 {
			lines = append(lines, styleDim.Render("no hosts yet:"), styleDim.Render("press n to add one"))
		} else {
			lines = append(lines, styleDim.Render("no matches"))
		}
	}
	open := map[string]int{}
	for _, s := range m.sessions {
		open[s.Alias]++
	}
	for i := m.offset; i < len(m.visible) && i < m.offset+listH; i++ {
		h := m.hosts[m.visible[i]]
		shared := m.isShared(h)
		label := m.listLabel(h)
		dot := "  "
		if !shared && open[h.Alias()] > 0 {
			dot = styleOK.Render("● ")
		}
		detail := m.hostDetail(h)
		if m.prefs.HideDetails {
			detail = ""
		}
		text := label
		if rest := inner - 2 - ansi.StringWidth(label) - 1; rest > 3 && detail != "" {
			text += " " + ansi.Truncate(detail, rest, "…")
		}
		if i == m.cursor {
			st := styleSelected
			if m.focus == focusSidebar {
				st = styleSelFocus
			}
			if shared {
				st = st.Faint(true)
			}
			lines = append(lines, dot+st.Render(fit(text, inner-2)))
			continue
		}
		if shared {
			lines = append(lines, dot+styleShared.Render(text))
			continue
		}
		line := label
		if detail != "" && len(text) > len(label) {
			line += " " + styleDim.Render(strings.TrimPrefix(text, label+" "))
		}
		lines = append(lines, dot+line)
	}
	return lines
}

func (m *Model) sidebarTitle() string {
	t := fmt.Sprintf("Servers %d", len(m.hosts))
	if m.prefs.SortAZ {
		t += " · A–Z"
	}
	return t
}

func (m *Model) tabBar(x0, w int) string {
	var sb strings.Builder
	used := 0
	m.tabX = m.tabX[:0]
	for i, s := range m.sessions {
		label := fmt.Sprintf(" %d %s ", i+1, s.Alias)
		st := styleTabInactive
		if dead, _ := s.Exited(); dead {
			label = fmt.Sprintf(" %d %s ✗ ", i+1, s.Alias)
			st = styleTabDead
		}
		if i == m.active {
			st = styleTabActive
		}
		lw := ansi.StringWidth(label)
		if used+lw+1 > w {
			sb.WriteString(styleDim.Render("…"))
			used++
			break
		}
		sb.WriteString(st.Render(label) + " ")
		m.tabX = append(m.tabX, [2]int{x0 + used, x0 + used + lw})
		used += lw + 1
	}
	if len(m.sessions) == 0 {
		sb.WriteString(styleDim.Render(" no open connections"))
	}
	return fit(sb.String(), w)
}

func helpLines() []string {
	k := func(keys, desc string) string {
		return "  " + styleKey.Render(fmt.Sprintf("%-16s", keys)) + desc
	}
	return []string{
		styleTitle.Render("hopper — shortcuts"),
		"",
		styleAccent.Render("Anywhere"),
		k("alt+1…9", "go to tab N"),
		k("alt+[  alt+]", "previous / next tab"),
		k("alt+s", "toggle server list ↔ terminal"),
		"",
		styleAccent.Render("In the terminal (press " + PrefixKey + ", then…)"),
		k("s  tab  esc", "go to the server list"),
		k("n p  ← →", "next / previous tab"),
		k("1…9", "go to tab N"),
		k("[  pgup", "scroll back through history (q to return)"),
		k("c", "new connection to the same host"),
		k("x", "close the tab"),
		k("r", "reconnect"),
		k("e", "edit the tab's host"),
		k("k", "closed tab, host key changed: remove the old key and reconnect"),
		k("b", "show/hide the sidebar"),
		k("q", "quit"),
		k(PrefixKey, "send "+PrefixKey+" to the server"),
		"",
		styleAccent.Render("In the server list"),
		k("↑↓  j k", "move"),
		k("/", "filter (esc clears)"),
		k("s", "sort: file order ↔ A–Z (saved)"),
		k("v", "show/hide user@host details (saved)"),
		k("enter", "connect (or jump to its open tab)"),
		k("c", "always open a new connection"),
		k("e  n  d", "edit / new / delete host"),
		k("tab  "+PrefixKey, "go to the terminal"),
		k("[  ]  1…9", "switch tab"),
		k("r", "reload ~/.ssh/config"),
		k("q", "quit"),
		"",
		styleAccent.Render("Mouse"),
		k("click", "select host / tab / field, focus the terminal"),
		k("wheel", "scroll history (or the list / editor)"),
		k("double click", "connect to the host"),
		k("middle click", "close a tab"),
		"",
		styleDim.Render("To select/copy text hold shift (or option on macOS) while"),
		styleDim.Render("dragging, or start hopper with --no-mouse."),
		"",
		styleDim.Render("press any key to close"),
	}
}

func welcomeLines(w, h int) []string {
	art := []string{
		styleTitle.Render("hopper"),
		styleDim.Render("hop between servers over ssh"),
		"",
		"pick a server and press " + styleKey.Render("enter"),
		styleKey.Render("/") + " filter · " + styleKey.Render("n") + " new host · " + styleKey.Render("?") + " help",
	}
	lines := make([]string, 0, h)
	top := max((h-len(art))/2, 0)
	for range top {
		lines = append(lines, "")
	}
	for _, l := range art {
		pad := max((w-ansi.StringWidth(l))/2, 0)
		lines = append(lines, strings.Repeat(" ", pad)+l)
	}
	return lines
}

func (m *Model) statusBar() string {
	var mode string
	var hints [][2]string
	switch {
	case m.confirm != nil:
		mode = stylePref.Render("CONFIRM")
	case m.scrolling:
		mode = stylePref.Render("SCROLL")
		hints = [][2]string{{"↑↓ jk", "line"}, {"pgup/pgdn", "page"}, {"u/d", "half page"}, {"g/G", "top/bottom"}, {"q", "back to live"}}
	case m.prefix:
		mode = stylePref.Render(PrefixKey)
		hints = [][2]string{{"s", "servers"}, {"n/p", "tab"}, {"x", "close"}, {"c", "duplicate"}, {"e", "edit"}, {"b", "sidebar"}, {"?", "help"}}
	case m.focus == focusForm:
		mode = styleMode.Render("EDIT")
	case m.focus == focusTerm:
		mode = styleMode.Render("TERMINAL")
		hints = [][2]string{{PrefixKey, "commands"}, {PrefixKey + " s", "servers"}, {"alt+1…9", "tabs"}, {PrefixKey + " ?", "help"}}
	default:
		mode = styleMode.Render("SERVERS")
		hints = [][2]string{{"enter", "connect"}, {"/", "filter"}, {"s", "sort"}, {"e", "edit"}, {"n", "new"}, {"d", "delete"}, {"tab", "terminal"}, {"?", "help"}}
	}
	left := mode + " "
	if m.confirm != nil {
		left += styleBar.Render(m.confirm.msg)
	} else {
		for _, h := range hints {
			left += styleBarKy.Render(h[0]) + styleBar.Render(" "+h[1]+"  ")
		}
	}
	right := ""
	if m.status != "" && m.confirm == nil {
		st := styleOK
		if m.statusErr {
			st = styleErr
		}
		right = st.Background(lipgloss.Color("235")).Render(" " + m.status + " ")
	}
	lw := ansi.StringWidth(left)
	rw := ansi.StringWidth(right)
	if lw+rw > m.w {
		left = ansi.Truncate(left, max(m.w-rw, 0), "…")
		lw = ansi.StringWidth(left)
	}
	return left + styleBar.Render(strings.Repeat(" ", max(m.w-lw-rw, 0))) + right
}

// View implements tea.Model.
func (m *Model) View() string {
	if m.w == 0 || m.h == 0 {
		return ""
	}
	if m.w < 40 || m.h < 10 {
		return "window too small"
	}
	bodyH := m.h - 1
	sw := m.sidebarWidth()
	mainW := m.w - sw

	var left []string
	if sw > 0 {
		left = box(m.sidebarLines(sw, bodyH), sw, bodyH, m.sidebarTitle(), m.focus == focusSidebar)
	}

	right := make([]string, 0, bodyH)
	right = append(right, m.tabBar(sw, mainW))
	panelH := bodyH - 1
	cols, rows := mainW-2, panelH-2
	s := m.activeSession()

	switch {
	case m.focus == focusForm && m.form != nil:
		file := m.cfgPath
		if m.form.host != nil {
			file = m.form.host.File.Path
		}
		right = append(right, box(m.form.view(cols, rows, file), mainW, panelH, m.form.title(), true)...)
	case m.showHelp:
		right = append(right, box(helpLines(), mainW, panelH, "Help", true)...)
	case s == nil:
		right = append(right, box(welcomeLines(cols, rows), mainW, panelH, "", false)...)
	default:
		content := strings.Split(s.Render(cols, rows, m.focus == focusTerm && !m.prefix && !m.scrolling), "\n")
		if dead, why := s.Exited(); dead {
			msg := styleErr.Render(" ✗ "+why+" ") + styleDim.Render("— enter reconnect · x close ")
			if hc := s.HostKeyChange(); hc != nil {
				msg = styleErr.Render(" ✗ host key for "+hc.Host+" changed ") +
					styleDim.Render("— ") + styleKey.Render("k") + styleDim.Render(" trust new key & reconnect · enter retry · x close ")
			}
			if len(content) > 0 {
				content[len(content)-1] = msg
			}
		}
		title := s.Alias
		if t := s.Title(); t != "" && t != s.Alias {
			title += " — " + t
		}
		if off, total := s.ScrollPos(); off > 0 {
			title += fmt.Sprintf(" · ↑%d of %d lines", off, total)
		}
		right = append(right, box(content, mainW, panelH, title, m.focus == focusTerm)...)
	}

	var sb strings.Builder
	for i := 0; i < bodyH; i++ {
		if sw > 0 {
			sb.WriteString(left[i])
		}
		if i < len(right) {
			sb.WriteString(right[i])
		}
		sb.WriteByte('\n')
	}
	sb.WriteString(m.statusBar())
	return sb.String()
}
