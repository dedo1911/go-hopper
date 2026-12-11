// hopper is a terminal UI to keep several ssh sessions open in tabs, with a
// filterable list of the hosts defined in ~/.ssh/config and an editor for
// their options.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/dedo1911/go-hopper/internal/sshconfig"
	"github.com/dedo1911/go-hopper/internal/ui"
)

var version = "dev"

func main() {
	cfgFlag := flag.String("F", "", "ssh config file (default ~/.ssh/config)")
	showVersion := flag.Bool("version", false, "print version and exit")
	noMouse := flag.Bool("no-mouse", false, "disable mouse support (keeps the terminal's native text selection)")
	flag.Parse()

	if *showVersion {
		fmt.Println("hopper", version)
		return
	}

	path, custom := *cfgFlag, true
	if path == "" {
		p, err := sshconfig.DefaultPath()
		if err != nil {
			fmt.Fprintln(os.Stderr, "hopper:", err)
			os.Exit(1)
		}
		path, custom = p, false
	}

	m, err := ui.New(path, custom, !*noMouse)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hopper:", err)
		os.Exit(1)
	}
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if !*noMouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "hopper:", err)
		os.Exit(1)
	}
}
