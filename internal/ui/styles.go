package ui

import "github.com/charmbracelet/lipgloss"

var (
	colAccent = lipgloss.Color("141")
	colDim    = lipgloss.Color("243")
	colBorder = lipgloss.Color("238")
	colOK     = lipgloss.Color("78")
	colErr    = lipgloss.Color("203")
	colWarn   = lipgloss.Color("214")

	styleAccent     = lipgloss.NewStyle().Foreground(colAccent)
	styleDim        = lipgloss.NewStyle().Foreground(colDim)
	styleShared     = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Italic(true)
	styleTitle      = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleErr        = lipgloss.NewStyle().Foreground(colErr)
	styleOK         = lipgloss.NewStyle().Foreground(colOK)
	styleKey        = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleLabel      = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	styleLabelFocus = lipgloss.NewStyle().Foreground(colAccent).Bold(true)

	styleSelected = lipgloss.NewStyle().Background(lipgloss.Color("237")).Bold(true)
	styleSelFocus = lipgloss.NewStyle().Background(colAccent).Foreground(lipgloss.Color("16")).Bold(true)

	styleTabActive   = lipgloss.NewStyle().Background(colAccent).Foreground(lipgloss.Color("16")).Bold(true)
	styleTabInactive = lipgloss.NewStyle().Background(lipgloss.Color("236")).Foreground(lipgloss.Color("250"))
	styleTabDead     = lipgloss.NewStyle().Background(lipgloss.Color("236")).Foreground(colErr)

	styleBar   = lipgloss.NewStyle().Background(lipgloss.Color("235")).Foreground(lipgloss.Color("250"))
	styleMode  = lipgloss.NewStyle().Background(colAccent).Foreground(lipgloss.Color("16")).Bold(true).Padding(0, 1)
	stylePref  = lipgloss.NewStyle().Background(colWarn).Foreground(lipgloss.Color("16")).Bold(true).Padding(0, 1)
	styleBarKy = lipgloss.NewStyle().Background(lipgloss.Color("235")).Foreground(colAccent).Bold(true)
)
