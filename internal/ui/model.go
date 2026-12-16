// Package ui is the Bubble Tea application: a filterable server list on the
// left, tabs with live ssh terminals on the right.
package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/dedo1911/go-hopper/internal/settings"
	"github.com/dedo1911/go-hopper/internal/sshconfig"
	"github.com/dedo1911/go-hopper/internal/term"
)

type focusArea int

const (
	focusSidebar focusArea = iota
	focusTerm
	focusForm
)

// PrefixKey is the key that, pressed in a terminal, introduces a hopper
// command instead of being sent to ssh.
const PrefixKey = "ctrl+g"

type outputMsg struct{}
type clearStatusMsg struct{ seq int }

// fullScreenDoneMsg reports the end of an ssh run outside of the tabs.
type fullScreenDoneMsg struct {
	alias string
	err   error
}

type confirm struct {
	msg    string
	action func(m *Model) tea.Cmd
}

// Model is the root Bubble Tea model.
type Model struct {
	cfgPath string // file read and edited
	sshF    string // passed to ssh -F ("" = ssh default lookup)
	cfg     *sshconfig.Config
	hosts   []*sshconfig.Host

	filter    textinput.Model
	filtering bool
	prefs     settings.Settings // persisted UI preferences
	prefsPath string
	visible   []int // indexes into hosts matching the filter
	cursor    int
	offset    int

	noTabs   bool // no pseudo-terminals here: run ssh full screen instead
	sessions []*term.Session
	active   int
	nextID   int
	notify   chan int

	focus       focusArea
	prevFocus   focusArea
	prefix      bool
	scrolling   bool // browsing the active session's history
	scrollSess  *term.Session
	showSidebar bool
	showHelp    bool
	form        *form
	confirm     *confirm

	status    string
	statusErr bool
	statusSeq int

	w, h int

	mouse     bool     // mouse reporting enabled
	tabX      [][2]int // screen columns of each tab label, from the last View
	lastClick time.Time
	lastIdx   int
	mouseBtn  bool // a button is held over the terminal (drag forwarding)
}

// New builds the model. cfgPath is the config to edit; custom tells whether
// it was given explicitly (then ssh is run with -F cfgPath).
func New(cfgPath string, custom, mouse bool) (*Model, error) {
	m := &Model{
		mouse:       mouse,
		noTabs:      !term.TabsSupported(),
		cfgPath:     cfgPath,
		notify:      make(chan int, 1),
		showSidebar: true,
	}
	if custom {
		m.sshF = cfgPath
	}
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter servers"
	ti.PromptStyle = styleAccent
	ti.PlaceholderStyle = styleDim
	m.filter = ti
	if p, err := settings.Path(); err == nil {
		m.prefsPath = p
		m.prefs, _ = settings.Load(p) // a broken file just means defaults
	}
	if err := m.reload(""); err != nil {
		return nil, err
	}
	return m, nil
}

// savePrefs persists the UI preferences, reporting failures in the status.
func (m *Model) savePrefs(ok string) tea.Cmd {
	if m.prefsPath == "" {
		return m.setStatus(ok, false)
	}
	if err := settings.Save(m.prefsPath, m.prefs); err != nil {
		return m.setStatus("cannot save settings: "+err.Error(), true)
	}
	return m.setStatus(ok, false)
}

func (m *Model) reload(selectAlias string) error {
	cfg, err := sshconfig.Load(m.cfgPath)
	if err != nil {
		return err
	}
	m.cfg = cfg
	m.hosts = cfg.Hosts()
	m.applyFilter()
	if selectAlias != "" {
		for i, hi := range m.visible {
			if m.hosts[hi].Alias() == selectAlias {
				m.cursor = i
			}
		}
	}
	return nil
}

func (m *Model) applyFilter() {
	terms := strings.Fields(strings.ToLower(m.filter.Value()))
	m.visible = m.visible[:0]
	for i, h := range m.hosts {
		hay := strings.ToLower(strings.Join(h.Patterns, " ") + " " + m.hostDetail(h))
		ok := true
		for _, t := range terms {
			if !strings.Contains(hay, t) {
				ok = false
				break
			}
		}
		if ok {
			m.visible = append(m.visible, i)
		}
	}
	if m.prefs.SortAZ {
		sort.SliceStable(m.visible, func(a, b int) bool {
			la := strings.ToLower(m.listLabel(m.hosts[m.visible[a]]))
			lb := strings.ToLower(m.listLabel(m.hosts[m.visible[b]]))
			return la < lb
		})
	}
	if m.cursor >= len(m.visible) {
		m.cursor = max(len(m.visible)-1, 0)
	}
}

// isShared reports whether h is a settings block without its own HostName
// (e.g. "Host a b c" holding User/Port shared by the a, b and c blocks).
// Such blocks are listed greyed out.
func (m *Model) isShared(h *sshconfig.Host) bool {
	return !h.HasHostName()
}

// listLabel is the name shown in the server list.
func (m *Model) listLabel(h *sshconfig.Host) string {
	if m.isShared(h) {
		return strings.Join(h.Patterns, " ")
	}
	return h.Alias()
}

// hostDetail is the dim text after the name: the effective user@host:port
// ssh would use, including values inherited from other blocks.
func (m *Model) hostDetail(h *sshconfig.Host) string {
	if m.isShared(h) && len(h.Patterns) > 1 {
		return "shared settings"
	}
	alias := h.Alias()
	host := m.cfg.EffectiveValue(alias, "HostName")
	if host == "" && m.isShared(h) {
		return "shared settings"
	}
	d := host
	if u := m.cfg.EffectiveValue(alias, "User"); u != "" {
		d = u + "@" + d
	}
	if p := m.cfg.EffectiveValue(alias, "Port"); p != "" && p != "22" {
		d += ":" + p
	}
	if pj := m.cfg.EffectiveValue(alias, "ProxyJump"); pj != "" && !strings.EqualFold(pj, "none") {
		d += " via " + pj
	} else if pc := m.cfg.EffectiveValue(alias, "ProxyCommand"); pc != "" && !strings.EqualFold(pc, "none") {
		d += " via proxy"
	}
	return d
}

// connectable says whether selecting h should open a connection. A shared
// settings block is not a server of its own when its aliases are defined by
// other blocks, or when it names several aliases.
func (m *Model) connectable(h *sshconfig.Host) (bool, string) {
	if !m.isShared(h) {
		return true, ""
	}
	if len(h.Patterns) > 1 || m.cfg.Defined(h.Alias(), h) {
		return false, "shared settings for " + strings.Join(h.Patterns, ", ") +
			": connect from their own entries (e edits this block)"
	}
	return true, "" // a lone alias without HostName: ssh resolves the name itself
}

func (m *Model) selectedHost() *sshconfig.Host {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return nil
	}
	return m.hosts[m.visible[m.cursor]]
}

func (m *Model) hostByAlias(alias string) *sshconfig.Host {
	for _, h := range m.hosts {
		if h.Alias() == alias {
			return h
		}
	}
	return nil
}

func (m *Model) activeSession() *term.Session {
	if m.active < 0 || m.active >= len(m.sessions) {
		return nil
	}
	return m.sessions[m.active]
}

func waitOutput(ch chan int) tea.Cmd {
	return func() tea.Msg {
		<-ch
		return outputMsg{}
	}
}

func (m *Model) setStatus(msg string, isErr bool) tea.Cmd {
	m.status, m.statusErr = msg, isErr
	m.statusSeq++
	seq := m.statusSeq
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{seq} })
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return waitOutput(m.notify)
}

// ---- layout ---------------------------------------------------------------

func (m *Model) sidebarWidth() int {
	if !m.showSidebar {
		return 0
	}
	return min(34, max(m.w/3, 20))
}

// termSize is the inner size of the terminal panel.
func (m *Model) termSize() (int, int) {
	return max(m.w-m.sidebarWidth()-2, 10), max(m.h-4, 3)
}

func (m *Model) resizeAll() {
	cols, rows := m.termSize()
	for _, s := range m.sessions {
		s.Resize(cols, rows)
	}
}

// ---- actions --------------------------------------------------------------

func (m *Model) connect(h *sshconfig.Host) tea.Cmd {
	if h == nil {
		return nil
	}
	if ok, why := m.connectable(h); !ok {
		return m.setStatus(why, false)
	}
	if m.noTabs {
		alias := h.Alias()
		return tea.Exec(term.NewFullScreen(alias, m.sshF), func(err error) tea.Msg {
			return fullScreenDoneMsg{alias, err}
		})
	}
	cols, rows := m.termSize()
	m.nextID++
	s, err := term.New(m.nextID, h.Alias(), m.sshF, cols, rows, m.notify)
	if err != nil {
		return m.setStatus("cannot start ssh: "+err.Error(), true)
	}
	m.sessions = append(m.sessions, s)
	m.active = len(m.sessions) - 1
	m.focus = focusTerm
	return nil
}

func (m *Model) switchOrConnect(h *sshconfig.Host) tea.Cmd {
	if h == nil {
		return nil
	}
	if ok, why := m.connectable(h); !ok {
		return m.setStatus(why, false)
	}
	for i, s := range m.sessions {
		if s.Alias == h.Alias() {
			m.active = i
			m.focus = focusTerm
			return nil
		}
	}
	return m.connect(h)
}

func (m *Model) selectTab(i int) {
	if i >= 0 && i < len(m.sessions) {
		m.active = i
	}
}

func (m *Model) moveTab(delta int) {
	if n := len(m.sessions); n > 0 {
		m.active = ((m.active+delta)%n + n) % n
	}
}

func (m *Model) closeActive() {
	s := m.activeSession()
	if s == nil {
		return
	}
	s.Close()
	m.sessions = append(m.sessions[:m.active], m.sessions[m.active+1:]...)
	if m.active >= len(m.sessions) {
		m.active = len(m.sessions) - 1
	}
	if len(m.sessions) == 0 {
		m.focus = focusSidebar
		m.showSidebar = true
		m.resizeAll()
	}
}

func (m *Model) runningSessions() int {
	n := 0
	for _, s := range m.sessions {
		if dead, _ := s.Exited(); !dead {
			n++
		}
	}
	return n
}

func (m *Model) quit() tea.Cmd {
	doQuit := func(m *Model) tea.Cmd {
		for _, s := range m.sessions {
			s.Close()
		}
		return tea.Quit
	}
	if n := m.runningSessions(); n > 0 {
		m.confirm = &confirm{
			msg:    fmt.Sprintf("%d %s still open. Quit? (y/N)", n, map[bool]string{true: "connection", false: "connections"}[n == 1]),
			action: doQuit,
		}
		return nil
	}
	return doQuit(m)
}

func (m *Model) openForm(h *sshconfig.Host) {
	m.form = newForm(m.cfg, h)
	m.prevFocus = m.focus
	m.focus = focusForm
}

func (m *Model) saveForm() tea.Cmd {
	patterns, opts, err := m.form.result(m.cfg)
	if err != nil {
		m.form.err = err.Error()
		return nil
	}
	if m.form.host == nil {
		err = m.cfg.Add(patterns, opts)
	} else {
		err = m.cfg.Update(m.form.host, patterns, opts)
	}
	if err == nil {
		err = m.cfg.Save()
	}
	if err != nil {
		m.form.err = err.Error()
		return nil
	}
	alias := ""
	for _, p := range patterns {
		if !strings.ContainsAny(p, "*?!") {
			alias = p
			break
		}
	}
	file := m.cfgPath
	if m.form.host != nil {
		file = m.form.host.File.Path
	}
	m.form = nil
	m.focus = focusSidebar
	m.filter.SetValue("")
	if err := m.reload(alias); err != nil {
		return m.setStatus(err.Error(), true)
	}
	return m.setStatus("saved to "+file, false)
}

// confirmHostKey asks before trusting a changed host key: the old key is
// removed from known_hosts and the session reconnects, after which ssh
// records the new key as for a first connection (depending on
// StrictHostKeyChecking it may ask to confirm it).
func (m *Model) confirmHostKey(s *term.Session, hc *term.HostKeyChange) {
	key := "the new key"
	if hc.Fingerprint != "" {
		key = strings.TrimSpace(hc.KeyType + " " + hc.Fingerprint)
	}
	m.confirm = &confirm{
		msg: fmt.Sprintf("Trust %s? Removes the old key for %s from %s:%d and reconnects (y/N)",
			key, hc.Host, hc.File, hc.Line),
		action: func(m *Model) tea.Cmd {
			if err := hc.RemoveOldKey(); err != nil {
				return m.setStatus(err.Error(), true)
			}
			if err := s.Restart(); err != nil {
				return m.setStatus(err.Error(), true)
			}
			return m.setStatus("old key removed (backup: "+hc.File+".old), reconnecting", false)
		},
	}
}

func (m *Model) askDelete(h *sshconfig.Host) {
	if h == nil {
		return
	}
	alias := h.Alias()
	m.confirm = &confirm{
		msg: fmt.Sprintf("Delete %q from %s? (y/N)", alias, h.File.Path),
		action: func(m *Model) tea.Cmd {
			if err := m.cfg.Delete(h); err != nil {
				return m.setStatus(err.Error(), true)
			}
			if err := m.cfg.Save(); err != nil {
				return m.setStatus(err.Error(), true)
			}
			if err := m.reload(""); err != nil {
				return m.setStatus(err.Error(), true)
			}
			return m.setStatus(alias+" deleted", false)
		},
	}
}

// ---- update ---------------------------------------------------------------

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.resizeAll()
		return m, nil
	case outputMsg:
		return m, waitOutput(m.notify)
	case fullScreenDoneMsg:
		cmd := m.setStatus(msg.alias+": "+term.ExitText(msg.err), msg.err != nil)
		if m.mouse {
			// Bubble Tea turns the mouse off for ssh, but not back on.
			cmd = tea.Batch(cmd, tea.EnableMouseCellMotion)
		}
		return m, cmd
	case clearStatusMsg:
		if msg.seq == m.statusSeq {
			m.status = ""
		}
		return m, nil
	case tea.KeyMsg:
		return m, m.keepScroll(m.handleKey(msg))
	case tea.MouseMsg:
		return m, m.keepScroll(m.handleMouse(msg))
	}
	return m, nil
}

// keepScroll ends scroll mode once the user leaves the session it was
// browsing (another tab, the sidebar, the editor, ...).
func (m *Model) keepScroll(cmd tea.Cmd) tea.Cmd {
	if m.scrolling && (m.focus != focusTerm || m.activeSession() != m.scrollSess) {
		m.scrolling = false
	}
	if m.scrolling {
		m.scrollSess = m.activeSession()
	}
	return cmd
}

func (m *Model) handleKey(k tea.KeyMsg) tea.Cmd {
	if m.confirm != nil {
		c := m.confirm
		m.confirm = nil
		if s := k.String(); s == "y" || s == "Y" {
			return c.action(m)
		}
		return nil
	}
	if m.showHelp {
		m.showHelp = false
		return nil
	}
	switch m.focus {
	case focusForm:
		res, cmd := m.form.update(k)
		switch res {
		case formCancel:
			m.form = nil
			m.focus = m.prevFocus
		case formSave:
			return m.saveForm()
		}
		return cmd
	case focusTerm:
		return m.handleTermKey(k)
	default:
		return m.handleSidebarKey(k)
	}
}

// globalTabKeys handles the tab shortcuts shared by every focus area.
// alt+N selects tab N, alt+[ / alt+] move between tabs.
func (m *Model) globalTabKeys(k tea.KeyMsg) bool {
	if !k.Alt || k.Type != tea.KeyRunes || len(k.Runes) != 1 {
		return false
	}
	switch r := k.Runes[0]; {
	case r >= '1' && r <= '9':
		m.selectTab(int(r - '1'))
		if len(m.sessions) > 0 {
			m.focus = focusTerm
		}
	case r == '[':
		m.moveTab(-1)
	case r == ']':
		m.moveTab(1)
	case r == 's':
		m.toggleFocus()
	default:
		return false
	}
	return true
}

func (m *Model) toggleFocus() {
	if m.focus == focusTerm {
		m.focus = focusSidebar
		if !m.showSidebar {
			m.showSidebar = true
			m.resizeAll()
		}
	} else if len(m.sessions) > 0 {
		m.focus = focusTerm
	}
}

func (m *Model) handleTermKey(k tea.KeyMsg) tea.Cmd {
	if m.scrolling {
		return m.handleScrollKey(k)
	}
	if m.prefix {
		m.prefix = false
		switch key := k.String(); key {
		case PrefixKey:
			if s := m.activeSession(); s != nil {
				s.Write([]byte{0x07})
			}
		case "s", "tab", "esc":
			m.toggleFocus()
		case "n", "l", "right":
			m.moveTab(1)
		case "p", "h", "left":
			m.moveTab(-1)
		case "[", "u", "pgup":
			if s := m.activeSession(); s != nil {
				if s.AltScreen() {
					return m.setStatus("no history while a full-screen program is running", true)
				}
				m.scrolling = true
				m.scrollSess = s
				if key != "[" {
					_, rows := m.termSize()
					s.ScrollBy(rows - 1)
				}
			}
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			m.selectTab(int(key[0] - '1'))
		case "x", "w":
			m.closeActive()
		case "r":
			if s := m.activeSession(); s != nil {
				if err := s.Restart(); err != nil {
					return m.setStatus(err.Error(), true)
				}
			}
		case "c":
			if s := m.activeSession(); s != nil {
				return m.connect(m.hostByAlias(s.Alias))
			}
		case "b", "z":
			m.showSidebar = !m.showSidebar
			m.resizeAll()
		case "e":
			if s := m.activeSession(); s != nil {
				if h := m.hostByAlias(s.Alias); h != nil {
					m.openForm(h)
				}
			}
		case "k":
			if s := m.activeSession(); s != nil {
				if hc := s.HostKeyChange(); hc != nil {
					m.confirmHostKey(s, hc)
				}
			}
		case "?":
			m.showHelp = true
		case "q":
			return m.quit()
		}
		return nil
	}
	if k.String() == PrefixKey {
		m.prefix = true
		return nil
	}
	if m.globalTabKeys(k) {
		return nil
	}
	s := m.activeSession()
	if s == nil {
		m.focus = focusSidebar
		return nil
	}
	if dead, _ := s.Exited(); dead {
		switch k.String() {
		case "enter", "r":
			if err := s.Restart(); err != nil {
				return m.setStatus(err.Error(), true)
			}
		case "x", "q":
			m.closeActive()
		case "k":
			if hc := s.HostKeyChange(); hc != nil {
				m.confirmHostKey(s, hc)
			}
		}
		return nil
	}
	modes := s.Modes()
	if b := keyBytes(k, modes.AppCursor, modes.BracketedPaste); len(b) > 0 {
		s.Write(b)
	}
	return nil
}

// handleScrollKey drives scroll mode (ctrl+g [), modelled on tmux copy mode.
func (m *Model) handleScrollKey(k tea.KeyMsg) tea.Cmd {
	s := m.activeSession()
	if s == nil {
		m.scrolling = false
		return nil
	}
	_, rows := m.termSize()
	switch k.String() {
	case "up", "k", "ctrl+p", "ctrl+y":
		s.ScrollBy(1)
	case "down", "j", "ctrl+n", "ctrl+e":
		s.ScrollBy(-1)
	case "pgup", "ctrl+b", "b":
		s.ScrollBy(rows - 1)
	case "pgdown", "ctrl+f", "f", " ":
		s.ScrollBy(-(rows - 1))
	case "ctrl+u", "u":
		s.ScrollBy(rows / 2)
	case "ctrl+d", "d":
		s.ScrollBy(-rows / 2)
	case "home", "g":
		s.ScrollToTop()
	case "end", "G":
		s.ScrollReset()
	case "q", "esc", "enter", "ctrl+c", PrefixKey:
		s.ScrollReset()
		m.scrolling = false
	}
	return nil
}

func (m *Model) handleSidebarKey(k tea.KeyMsg) tea.Cmd {
	// Fast typing can deliver several runes in one event ("/web"): handle
	// them one by one so commands and filter text both work.
	if k.Type == tea.KeyRunes && len(k.Runes) > 1 && !k.Paste && !m.filtering {
		var cmds []tea.Cmd
		for _, r := range k.Runes {
			cmds = append(cmds, m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: k.Alt}))
			if m.focus != focusSidebar {
				break
			}
		}
		return tea.Batch(cmds...)
	}
	if m.filtering {
		switch k.String() {
		case "esc":
			m.filtering = false
			m.filter.Blur()
			m.filter.SetValue("")
			m.applyFilter()
			return nil
		case "enter":
			m.filtering = false
			m.filter.Blur()
			if len(m.visible) == 1 {
				return m.switchOrConnect(m.selectedHost())
			}
			return nil
		case "up", "ctrl+p":
			m.cursor = max(m.cursor-1, 0)
			return nil
		case "down", "ctrl+n":
			m.cursor = min(m.cursor+1, max(len(m.visible)-1, 0))
			return nil
		}
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(k)
		m.cursor = 0
		m.applyFilter()
		return cmd
	}
	if m.globalTabKeys(k) {
		return nil
	}
	switch key := k.String(); key {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, max(len(m.visible)-1, 0))
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = max(len(m.visible)-1, 0)
	case "pgup":
		m.cursor = max(m.cursor-10, 0)
	case "pgdown":
		m.cursor = min(m.cursor+10, max(len(m.visible)-1, 0))
	case "/":
		m.filtering = true
		return m.filter.Focus()
	case "s":
		// toggle file order / A-Z, keeping the selected host selected
		sel := m.selectedHost()
		m.prefs.SortAZ = !m.prefs.SortAZ
		m.applyFilter()
		for i, hi := range m.visible {
			if sel != nil && m.hosts[hi].Same(sel) {
				m.cursor = i
			}
		}
		if m.prefs.SortAZ {
			return m.savePrefs("sorted A–Z")
		}
		return m.savePrefs("file order")
	case "v":
		m.prefs.HideDetails = !m.prefs.HideDetails
		if m.prefs.HideDetails {
			return m.savePrefs("host details hidden")
		}
		return m.savePrefs("host details shown")
	case "enter":
		return m.switchOrConnect(m.selectedHost())
	case "c":
		return m.connect(m.selectedHost())
	case "e":
		if h := m.selectedHost(); h != nil {
			m.openForm(h)
		}
	case "n", "a":
		m.openForm(nil)
	case "d", "delete":
		m.askDelete(m.selectedHost())
	case "r":
		if err := m.reload(""); err != nil {
			return m.setStatus(err.Error(), true)
		}
		return m.setStatus("config reloaded", false)
	case "esc":
		if m.filter.Value() != "" {
			m.filter.SetValue("")
			m.applyFilter()
		} else {
			m.toggleFocus()
		}
	case "tab", PrefixKey:
		m.toggleFocus()
	case "[":
		m.moveTab(-1)
	case "]":
		m.moveTab(1)
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		m.selectTab(int(key[0] - '1'))
		if len(m.sessions) > 0 {
			m.focus = focusTerm
		}
	case "x":
		m.closeActive()
	case "?":
		m.showHelp = true
	case "q", "ctrl+c":
		return m.quit()
	}
	return nil
}
