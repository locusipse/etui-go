// Package look is what the terminal screens share: their colours and marks.
package look

import "charm.land/lipgloss/v2"

// Look renders text in the shared styles. The zero value renders it plain.
type Look struct{ Colour bool }

// Spinner is the moving mark of work in progress.
var Spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

var (
	title = lipgloss.NewStyle().Bold(true)
	dim   = lipgloss.NewStyle().Faint(true)
	busy  = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	good  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warn  = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	bad   = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
)

func (l Look) render(s lipgloss.Style, text string) string {
	if !l.Colour || text == "" {
		return text
	}
	return s.Render(text)
}

// Title is for headings and names.
func (l Look) Title(s string) string { return l.render(title, s) }

// Dim is for hints and what is past.
func (l Look) Dim(s string) string { return l.render(dim, s) }

// Busy is for work in progress.
func (l Look) Busy(s string) string { return l.render(busy, s) }

// Good is for success.
func (l Look) Good(s string) string { return l.render(good, s) }

// Warn is for what needs the person.
func (l Look) Warn(s string) string { return l.render(warn, s) }

// Bad is for failures and refusals.
func (l Look) Bad(s string) string { return l.render(bad, s) }
