package tui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type tuiThemeMode string

const (
	tuiThemeAuto  tuiThemeMode = "auto"
	tuiThemeDark  tuiThemeMode = "dark"
	tuiThemeLight tuiThemeMode = "light"
)

type tuiRole int

const (
	tuiRoleNormal tuiRole = iota
	tuiRoleValue
	tuiRoleLabel
	tuiRoleMuted
	tuiRoleDisabled
	tuiRoleBorder
	tuiRoleAccent
	tuiRoleSectionTitle
	tuiRoleNavActive
	tuiRoleNavInactive
	tuiRoleShortcut
	tuiRoleSuccess
	tuiRoleWarning
	tuiRoleError
	tuiRoleFieldText
	tuiRoleFieldPlaceholder
	tuiRoleFieldCursorLine
)

type tuiRoleColor struct {
	light string
	dark  string
}

type tuiTheme struct {
	mode tuiThemeMode
}

var tuiPalette = map[tuiRole]tuiRoleColor{
	tuiRoleNormal:           {light: "#202124", dark: "#f2f2f2"},
	tuiRoleValue:            {light: "#111827", dark: "#ffffff"},
	tuiRoleLabel:            {light: "#4b5563", dark: "#b8b8b8"},
	tuiRoleMuted:            {light: "#5f6670", dark: "#a6a6a6"},
	tuiRoleDisabled:         {light: "#7a808a", dark: "#777777"},
	tuiRoleBorder:           {light: "#b9c0c9", dark: "#6b6b6b"},
	tuiRoleAccent:           {light: "#e5483e", dark: "#e5483e"},
	tuiRoleSectionTitle:     {light: "#111827", dark: "#ffffff"},
	tuiRoleNavActive:        {light: "#e5483e", dark: "#e5483e"},
	tuiRoleNavInactive:      {light: "#4b5563", dark: "#b8b8b8"},
	tuiRoleShortcut:         {light: "#111827", dark: "#ffffff"},
	tuiRoleSuccess:          {light: "#1f7a3f", dark: "#6fdc8c"},
	tuiRoleWarning:          {light: "#8a5a00", dark: "#f2c94c"},
	tuiRoleError:            {light: "#b42318", dark: "#ff6b5f"},
	tuiRoleFieldText:        {light: "#111827", dark: "#ffffff"},
	tuiRoleFieldPlaceholder: {light: "#6b7280", dark: "#8a8a8a"},
	tuiRoleFieldCursorLine:  {light: "#f4e9e8", dark: "#262626"},
}

func resolveTUITheme() tuiTheme {
	mode := tuiThemeMode(strings.ToLower(strings.TrimSpace(os.Getenv("SNAILMAIL_TUI_THEME"))))
	switch mode {
	case tuiThemeDark, tuiThemeLight:
		return tuiTheme{mode: mode}
	default:
		return tuiTheme{mode: tuiThemeAuto}
	}
}

func (t tuiTheme) color(role tuiRole) lipgloss.TerminalColor {
	roleColor, ok := tuiPalette[role]
	if !ok {
		roleColor = tuiPalette[tuiRoleNormal]
	}
	switch t.mode {
	case tuiThemeDark:
		return lipgloss.Color(roleColor.dark)
	case tuiThemeLight:
		return lipgloss.Color(roleColor.light)
	default:
		return lipgloss.AdaptiveColor{Light: roleColor.light, Dark: roleColor.dark}
	}
}
