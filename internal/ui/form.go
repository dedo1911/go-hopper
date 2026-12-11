package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/dedo1911/go-hopper/internal/sshconfig"
)

type knownOpt struct {
	key, placeholder, help string
}

// Options offered in the editor, in display order. Anything else already
// present in the block is shown after these, and new ones can be added.
var knownOpts = []knownOpt{
	{"HostName", "10.0.0.10 / server.example.com", "Real host name or IP to connect to"},
	{"User", "root", "Remote user"},
	{"Port", "22", "TCP port of the ssh server"},
	{"IdentityFile", "~/.ssh/id_ed25519", "Private key (comma-separated for several)"},
	{"IdentitiesOnly", "yes", "Only use the configured IdentityFile keys (yes/no)"},
	{"ProxyJump", "bastion", "Jump host(s), chain with commas: a,b"},
	{"ProxyCommand", "ssh -W %h:%p bastion", "Command used as transport (%h host, %p port, %r user)"},
	{"ForwardAgent", "yes", "Forward the local ssh-agent (yes/no)"},
	{"LocalForward", "8080 localhost:80", "Local→remote tunnel (comma-separated for several)"},
	{"RemoteForward", "9090 localhost:3000", "Remote→local tunnel (comma-separated for several)"},
	{"DynamicForward", "1080", "Local SOCKS proxy port"},
	{"ServerAliveInterval", "30", "Seconds between keepalive messages"},
	{"ServerAliveCountMax", "3", "Unanswered keepalives before disconnecting"},
	{"RequestTTY", "yes", "Request a tty (yes/no/force/auto)"},
	{"RemoteCommand", "tmux new -A -s main", "Command run on login instead of the shell"},
	{"StrictHostKeyChecking", "accept-new", "Host key verification (yes/no/accept-new/ask)"},
	{"UserKnownHostsFile", "~/.ssh/known_hosts", "known_hosts file"},
	{"Compression", "yes", "Compression (yes/no)"},
	{"ControlMaster", "auto", "Connection multiplexing (auto/yes/no)"},
	{"ControlPath", "~/.ssh/cm-%r@%h:%p", "Multiplexing socket path"},
	{"ControlPersist", "10m", "How long the master connection stays open"},
	{"LogLevel", "ERROR", "QUIET/FATAL/ERROR/INFO/VERBOSE/DEBUG"},
}

const newOptKey = "+"

type formField struct {
	key   string // "Host", option key, or newOptKey
	help  string
	multi bool
	input textinput.Model
}

type form struct {
	host   *sshconfig.Host // nil when creating
	fields []formField
	focus  int
	offset int
	err    string
	listH  int // visible field rows, from the last view
}

func newInput(value, placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = placeholder
	ti.CharLimit = 0
	ti.SetValue(value)
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(colDim)
	return ti
}

func newForm(h *sshconfig.Host) *form {
	f := &form{host: h}
	get := func(key string) string {
		if h == nil {
			return ""
		}
		if sshconfig.IsMultiValued(key) {
			return strings.Join(h.GetAll(key), ", ")
		}
		return h.Get(key)
	}
	hostVal := ""
	if h != nil {
		hostVal = strings.Join(h.Patterns, " ")
	}
	f.fields = append(f.fields, formField{
		key: "Host", help: "Alias used to connect (space-separated for several)",
		input: newInput(hostVal, "server-name"),
	})
	known := map[string]bool{}
	for _, o := range knownOpts {
		known[strings.ToLower(o.key)] = true
		f.fields = append(f.fields, formField{
			key: o.key, help: o.help, multi: sshconfig.IsMultiValued(o.key),
			input: newInput(get(o.key), o.placeholder),
		})
	}
	if h != nil {
		for _, o := range h.Options {
			lk := strings.ToLower(o.Key)
			if known[lk] {
				continue
			}
			known[lk] = true
			f.fields = append(f.fields, formField{
				key: o.Key, help: "Option already in the file (clear it to remove)",
				multi: sshconfig.IsMultiValued(o.Key), input: newInput(get(o.Key), ""),
			})
		}
	}
	f.fields = append(f.fields, formField{
		key: newOptKey, help: "Add another option: \"Key value\", e.g. AddKeysToAgent yes",
		input: newInput("", "Key value"),
	})
	f.fields[0].input.Focus()
	return f
}

func (f *form) title() string {
	if f.host == nil {
		return "New host"
	}
	return "Edit " + f.host.Alias()
}

func (f *form) setFocus(i int) {
	if i < 0 {
		i = len(f.fields) - 1
	}
	if i >= len(f.fields) {
		i = 0
	}
	f.fields[f.focus].input.Blur()
	f.focus = i
	f.fields[i].input.Focus()
}

type formResult int

const (
	formContinue formResult = iota
	formCancel
	formSave
)

func (f *form) update(msg tea.KeyMsg) (formResult, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return formCancel, nil
	case "ctrl+s":
		return formSave, nil
	case "tab", "down", "enter":
		f.setFocus(f.focus + 1)
		return formContinue, nil
	case "shift+tab", "up":
		f.setFocus(f.focus - 1)
		return formContinue, nil
	}
	var cmd tea.Cmd
	f.fields[f.focus].input, cmd = f.fields[f.focus].input.Update(msg)
	f.err = ""
	return formContinue, cmd
}

// result validates the form and returns the host patterns and options.
func (f *form) result(cfg *sshconfig.Config) ([]string, []sshconfig.Option, error) {
	patterns := strings.Fields(f.fields[0].input.Value())
	if len(patterns) == 0 {
		return nil, nil, fmt.Errorf("the Host field is required")
	}
	for _, p := range patterns {
		if !strings.ContainsAny(p, "*?!") && cfg.HasAlias(p, f.host) {
			return nil, nil, fmt.Errorf("a host named %q already exists", p)
		}
	}
	var opts []sshconfig.Option
	for _, fl := range f.fields[1:] {
		v := strings.TrimSpace(fl.input.Value())
		if v == "" {
			continue
		}
		if fl.key == newOptKey {
			k, val, _ := strings.Cut(strings.Replace(v, "=", " ", 1), " ")
			val = strings.TrimSpace(val)
			if k == "" || val == "" {
				return nil, nil, fmt.Errorf("new option: use the \"Key value\" format")
			}
			opts = append(opts, sshconfig.Option{Key: k, Value: val})
			continue
		}
		if strings.EqualFold(fl.key, "Port") {
			if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 65535 {
				return nil, nil, fmt.Errorf("invalid port: %q", v)
			}
		}
		if fl.multi {
			for part := range strings.SplitSeq(v, ",") {
				if part = strings.TrimSpace(part); part != "" {
					opts = append(opts, sshconfig.Option{Key: fl.key, Value: part})
				}
			}
			continue
		}
		opts = append(opts, sshconfig.Option{Key: fl.key, Value: v})
	}
	return patterns, opts, nil
}

func (f *form) view(width, height int, file string) []string {
	const labelW = 24
	// marker(2) + label + space(1) + input (Width cells + 1 for the cursor)
	inputW := max(width-labelW-4, 10)
	var lines []string
	lines = append(lines, styleDim.Render("file: "+file), "")

	listH := max(height-6, 1)
	f.listH = listH
	if f.focus < f.offset {
		f.offset = f.focus
	}
	if f.focus >= f.offset+listH {
		f.offset = f.focus - listH + 1
	}
	for i := f.offset; i < len(f.fields) && i < f.offset+listH; i++ {
		fl := &f.fields[i]
		fl.input.Width = inputW
		label := fl.key
		if label == newOptKey {
			label = "+ new option"
		}
		marker := "  "
		ls := styleLabel
		if i == f.focus {
			marker = styleAccent.Render("▸ ")
			ls = styleLabelFocus
		}
		lines = append(lines, marker+ls.Width(labelW).Render(label)+" "+fl.input.View())
	}
	for len(lines) < listH+2 {
		lines = append(lines, "")
	}
	lines = append(lines, "")
	if f.err != "" {
		lines = append(lines, styleErr.Render("✗ "+f.err))
	} else {
		lines = append(lines, styleDim.Render(f.fields[f.focus].help))
	}
	lines = append(lines, "",
		styleKey.Render("tab/↑↓")+styleDim.Render(" field  ")+
			styleKey.Render("ctrl+s")+styleDim.Render(" save  ")+
			styleKey.Render("esc")+styleDim.Render(" cancel"))
	return lines
}
