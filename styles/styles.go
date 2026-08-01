package styles

import "github.com/charmbracelet/lipgloss"

var (
	success = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	warn    = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	err     = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	key     = lipgloss.NewStyle().Foreground(lipgloss.Color("36")).Bold(true)
	info    = lipgloss.NewStyle().Foreground(lipgloss.Color("Cyan")).Bold(true)
)

func Success(msg string) string { return success.Render(msg) }
func Warn(msg string) string    { return warn.Render(msg) }
func Error(msg string) string   { return err.Render(msg) }
func Key(msg string) string     { return key.Render(msg) }
func Info(msg string) string    { return info.Render(msg) }
