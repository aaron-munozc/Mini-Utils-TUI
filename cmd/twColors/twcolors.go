package twColors

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/gamut"
	"github.com/spf13/cobra"
	"golang.design/x/clipboard"
)

var (
	Cmd = &cobra.Command{
		Use:   "twcolors",
		Args:  cobra.NoArgs,
		Short: "Explore and copy Tailwind CSS colors in your terminal",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := clipboard.Init(); err != nil {
				return fmt.Errorf("failed to initialize clipboard: %w", err)
			}

			p := tea.NewProgram(initialModel(), tea.WithAltScreen())
			if _, err := p.Run(); err != nil {
				return fmt.Errorf("TUI error: %w", err)
			}
			return nil
		},
	}
)

var familyOrder = []colorName{
	colorRed, colorOrange, colorAmber, colorYellow, colorLime, colorGreen, colorEmerald,
	colorTeal, colorCyan, colorSky, colorBlue, colorIndigo, colorViolet, colorPurple,
	colorFuchsia, colorPink, colorRose, colorSlate, colorGray, colorZinc, colorNeutral, colorStone,
}

var shadeLevels = []int{50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950}
var blends = gamut.Blends(lipgloss.Color("#00C9FF"), lipgloss.Color("#92FE9D"), 50)

type Color struct {
	Family colorName
	Shade  int
	Hex    lipgloss.Color
}

type Model struct {
	width, height    int
	cursorX, cursorY int
	clipboard        string
	clipboardTime    time.Time
	filter           string
	isSearching      bool
	boxStyle         lipgloss.Style
	hideLabels       bool
	currentFormat    colorFormat
}

func initialModel() Model {
	return Model{
		boxStyle: lipgloss.NewStyle().
			Width(6).
			Height(2).
			Align(lipgloss.Center, lipgloss.Center),
		currentFormat: HEX,
	}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.isSearching {
			return m.handleSearchKey(msg)
		}
		return m.handleNormalKey(msg)
	}
	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "esc":
		m.isSearching = false
		m.filter = ""
	case "backspace":
		if len(m.filter) > 0 {
			m.filter = m.filter[:len(m.filter)-1]
		}
	default:
		if len(msg.String()) == 1 {
			m.filter += strings.ToLower(msg.String())
			for i, family := range familyOrder {
				if strings.HasPrefix(string(family), m.filter) {
					m.cursorX = i
					break
				}
			}
		}
	}
	// This returns the modified copy of the model, which is exactly what Bubble Tea wants!
	return m, nil
}

func (m Model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "left", "h":
		if m.cursorX > 0 {
			m.cursorX--
		}
	case "right", "l":
		if m.cursorX < len(familyOrder)-1 {
			m.cursorX++
		}
	case "up", "k":
		if m.cursorY > 0 {
			m.cursorY--
		}
	case "down", "j":
		if m.cursorY < len(shadeLevels)-1 {
			m.cursorY++
		}
	case "/":
		m.isSearching = true
	case "tab", "f":
		m.currentFormat = (m.currentFormat + 1) % 2
	case "enter":
		selectedColor := m.getSelectedColor()
		val := palette[selectedColor.Family][selectedColor.Shade].GetByFormat(m.currentFormat)
		clipboard.Write(clipboard.FmtText, []byte(val))
		m.clipboard = val
		m.clipboardTime = time.Now()
	case " ":
		m.hideLabels = !m.hideLabels
	}
	return m, nil
}

func (m Model) getSelectedColor() Color {
	fam := familyOrder[m.cursorX]
	sha := shadeLevels[m.cursorY]
	return Color{Family: fam, Shade: sha, Hex: lipgloss.Color(palette[fam][sha].Hex)}
}

func (m Model) View() string {
	if m.width < 60 || m.height < 15 {
		return "Terminal too small to display the palette."
	}

	// 1. Sidebar Details
	selected := m.getSelectedColor()
	sidebar := m.renderSidebar(selected)

	// 2. Color Grid
	grid := m.renderGrid()

	// 3. Assemble Body
	mainContent := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, grid)

	// 4. Footer / Status
	footer := m.renderFooter()

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center, mainContent, footer))
}

func (m Model) renderSidebar(c Color) string {
	style := lipgloss.NewStyle().Width(24).MarginRight(4).Padding(1)
	title := lipgloss.NewStyle().Bold(true).Foreground(c.Hex).Render(strings.ToUpper(string(c.Family)))
	shade := lipgloss.NewStyle().Foreground(lipgloss.Color("7")).Render(fmt.Sprintf(" Shade %d", c.Shade))

	preview := lipgloss.NewStyle().
		Background(c.Hex).
		Width(20).
		Height(5).
		MarginTop(1).
		MarginBottom(1).
		Align(lipgloss.Center, lipgloss.Center).
		Foreground(getContrastColor(c.Hex)).
		Render("PREVIEW")

	hexVal := fmt.Sprintf("HEX:   %s", palette[c.Family][c.Shade].Hex)
	oklchVal := fmt.Sprintf("OKLCH: %s", palette[c.Family][c.Shade].Oklch)

	return style.Render(title + shade + "\n" + preview + "\n\n" + hexVal + "\n" + oklchVal)
}

func (m Model) renderGrid() string {
	var rows []string
	for y, shade := range shadeLevels {
		var row []string
		for x, family := range familyOrder {
			hex := palette[family][shade].Hex
			isFocused := m.cursorX == x && m.cursorY == y

			box := m.boxStyle.Background(lipgloss.Color(hex))
			if isFocused {
				box = box.Border(lipgloss.InnerHalfBlockBorder(), true).BorderForeground(getContrastColor(lipgloss.Color(hex)))
			}

			label := ""
			if !m.hideLabels {
				label = getLabel(x, y)
			}
			if isFocused {
				label = "●"
			}

			row = append(row, box.Foreground(getContrastColor(lipgloss.Color(hex))).Render(label))
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, row...))
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (m Model) renderFooter() string {
	statusStyle := lipgloss.NewStyle().MarginTop(1)

	copyMsg := ""
	if time.Since(m.clipboardTime) < 2*time.Second {
		copyMsg = rainbow(lipgloss.NewStyle().Bold(true), fmt.Sprintf(" ✓ Copied %s", m.clipboard), blends)
	}

	help := "hjkl/arrows: move • /: search • f: format • space: labels • q: quit"
	if m.isSearching {
		help = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFA500")).Render("SEARCHING: " + m.filter + "_")
	}

	return statusStyle.Render(help + "\n" + copyMsg)
}

// Helpers

func getContrastColor(hex lipgloss.Color) lipgloss.Color {
	c, _ := colorful.Hex(string(hex))
	_, _, l := c.Hcl()
	if l < 0.5 {
		return "#FFFFFF"
	}
	return "#000000"
}

func getLabel(x, y int) string {
	char := string(rune('a' + x))
	num := strconv.Itoa(y)
	if y == 10 {
		num = ":"
	}
	return char + num
}

func rainbow(base lipgloss.Style, s string, colors []color.Color) string {
	var str string
	for i, ss := range s {
		c, _ := colorful.MakeColor(colors[i%len(colors)])
		str += base.Foreground(lipgloss.Color(c.Hex())).Render(string(ss))
	}
	return str
}
