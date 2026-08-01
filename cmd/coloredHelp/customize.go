package coloredHelp

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

// ---------- Design tokens ----------

var (
	primaryColor   = lipgloss.Color("#874BFD")
	secondaryColor = lipgloss.Color("#F28FAD")
	textColor      = lipgloss.Color("#D9D9D9")
	dimColor       = lipgloss.Color("#626262")
	successColor   = lipgloss.Color("#A8CC8C")
	errorColor     = lipgloss.Color("#E88388")
	borderActive   = lipgloss.Color("#874BFD")
	borderInactive = lipgloss.Color("#3C3836")
	bgHighlight    = lipgloss.Color("#2A2A37")
	bgSection      = lipgloss.Color("#1E1E2E")

	basePaneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			Padding(0, 1)

	headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFF")).
			Background(primaryColor).
			Padding(0, 2).
			Bold(true)

	subTitleStyle = lipgloss.NewStyle().
			Foreground(primaryColor).
			Bold(true)

	sectionLabelStyle = lipgloss.NewStyle().
				Foreground(dimColor).
				Background(bgSection).
				Padding(0, 1).
				Bold(true)

	dimStyle       = lipgloss.NewStyle().Foreground(dimColor)
	propLabelStyle = lipgloss.NewStyle().Foreground(dimColor).Width(24)
	propValueStyle = lipgloss.NewStyle().Foreground(textColor)
	activeRowStyle = lipgloss.NewStyle().Background(bgHighlight)

	inputBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(primaryColor).
				Padding(0, 1)

	statusStyle = lipgloss.NewStyle().Padding(0, 1)

	cursorGlyph = lipgloss.NewStyle().Foreground(secondaryColor).Bold(true).Render("▸")
	noGlyph     = "  "
)

// ---------- Preview placeholder ----------

// PLACEHOLDER is a representative snippet of CLI help text used to show the
// theme live as the user edits colours. It deliberately exercises every token
// type: sections, subcommands, flags, brackets, angles, quoted strings, and
// label lines.
const PLACEHOLDER = `MyCLI — a sample tool for demonstrating themed help output.

Usage:
  mycli [command] [flags]

Available Commands:
  help        Show help for a command
  init        Initialize the configuration
  start       Start the service
  stop        Stop the service
  status      Show the current status

Flags:
  -h, --help             Show help for MyCLI
  -v, --version          Print the version number
  -o, --output <file>    Write output to <file>
      --dry-run          Preview changes without applying them

Examples:
  mycli start --output "results.json"
  mycli init --dry-run

Docs: https://example.com/mycli
`

// ---------- Token descriptor ----------

// tokenDef wires a human-readable token name to the renderer key used in
// the styles map. The key must match what helpers.go passes to renderToken.
type tokenDef struct {
	Name        string // display label in the TUI list
	RendererKey string // key in the Renderers map (e.g. "flagStyle")
}

// knownTokens is the canonical ordered list of theme tokens.
// Order here determines the order shown in the TUI list.
var knownTokens = []tokenDef{
	{"Flag", "flagStyle"},
	{"Brackets", "bracketStyle"},
	{"Angles", "angleStyle"},
	{"Subcommand", "subcommandStyle"},
	{"Quoted", "quotedStyle"},
	{"Label", "labelStyle"},
	{"Label Value", "labelValueStyle"},
	{"Section", "sectionStyle"},
	{"Description", "descStyle"},
	{"Default Text", "defaultTextStyle"},
}

// ---------- TUI types ----------

type viewState int

const (
	stateList viewState = iota
	stateEdit
)

type editableKind int

const (
	kindString editableKind = iota
	kindBool
)

// tokenStyle holds the live, editable state for one token.
type tokenStyle struct {
	Name        string
	RendererKey string
	Color       string
	To          string
	Bold        bool
	Italic      bool
}

type themeItem struct {
	Index int
	Name  string
	Token tokenStyle
}

func (t themeItem) Title() string { return t.Name }
func (t themeItem) Description() string {
	var parts []string
	if t.Token.Color != "" {
		parts = append(parts, "fg "+t.Token.Color)
	}
	if t.Token.To != "" {
		parts = append(parts, "→ "+t.Token.To)
	}
	if t.Token.Bold {
		parts = append(parts, "bold")
	}
	if t.Token.Italic {
		parts = append(parts, "italic")
	}
	if len(parts) == 0 {
		return "no styles set"
	}
	return strings.Join(parts, "  ")
}
func (t themeItem) FilterValue() string { return t.Name }

type editorField struct {
	Key   string
	Label string
	Kind  editableKind
	Value string
}

// ---------- Model ----------

type configModel struct {
	tokens []tokenStyle
	list   list.Model
	ti     textinput.Model

	state       viewState
	item        themeItem
	fields      []editorField
	cursor      int
	statusMsg   string
	statusIsErr bool
	width       int
	height      int
}

// ---------- Cobra command ----------

var DesignCmd = &cobra.Command{
	Use:   "design",
	Short: "Design your CLI help theme in an interactive UI",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Ensure global renderers are populated so initialModel can read them.
		if err := Init(); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not load styles: %v\n", err)
		}
		p := tea.NewProgram(initialModel(), tea.WithAltScreen())
		_, err := p.Run()
		return err
	},
}

// ---------- Initialisation ----------

func initialModel() *configModel {
	// Snapshot the current renderer configs into our editable token slice.
	snap := Renderers()
	tokens := make([]tokenStyle, 0, len(knownTokens))
	for _, def := range knownTokens {
		ts := tokenStyle{
			Name:        def.Name,
			RendererKey: def.RendererKey,
		}
		if r, ok := snap[def.RendererKey]; ok {
			ts.Color = r.Config.Foreground
			ts.To = r.Config.To
			ts.Bold = r.Config.Bold
			ts.Italic = r.Config.Italic
		}
		tokens = append(tokens, ts)
	}

	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(primaryColor).BorderLeftForeground(primaryColor)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(dimColor).BorderLeftForeground(primaryColor)
	delegate.Styles.NormalDesc = delegate.Styles.NormalDesc.Foreground(dimColor)
	delegate.ShowDescription = true

	m := &configModel{tokens: tokens, state: stateList}

	m.list = list.New(nil, delegate, 0, 0)
	m.list.Title = "Theme Tokens"
	m.list.Styles.Title = lipgloss.NewStyle().
		Background(primaryColor).Foreground(lipgloss.Color("#FFF")).Padding(0, 1).Bold(true)
	m.list.SetShowStatusBar(true)
	m.list.SetFilteringEnabled(true)
	m.list.SetShowHelp(false)

	m.ti = textinput.New()
	m.ti.Prompt = "  "
	m.ti.PromptStyle = lipgloss.NewStyle().Foreground(secondaryColor)
	m.ti.TextStyle = lipgloss.NewStyle().Foreground(textColor)
	m.ti.Cursor.Style = lipgloss.NewStyle().Foreground(secondaryColor).Bold(true)
	m.ti.CharLimit = 64

	m.rebuildList()
	return m
}

func (m *configModel) Init() tea.Cmd {
	return textinput.Blink
}

// ---------- Update ----------

func (m *configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		pw, ph := m.paneDims()
		m.list.SetSize(pw-4, ph-4)
		return m, nil

	case tea.KeyMsg:
		m.clearStatus()
		k := msg.String()

		if k == "ctrl+c" {
			return m, tea.Quit
		}
		if k == "ctrl+s" {
			m.save()
			return m, nil
		}

		switch m.state {
		case stateList:
			return m.updateList(msg)
		case stateEdit:
			return m.updateEdit(msg)
		}
	}
	return m, nil
}

func (m *configModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "enter":
		if sel, ok := m.list.SelectedItem().(themeItem); ok {
			m.item = sel
			m.fields = fieldsFor(sel.Token)
			m.cursor = 0
			m.state = stateEdit
			m.syncInput()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *configModel) updateEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.state = stateList
		m.ti.Blur()
		return m, nil

	case "up", "shift+tab":
		if m.cursor > 0 {
			m.commit()
			m.cursor--
			m.syncInput()
		}
		return m, nil

	case "down", "tab":
		last := len(m.fields) - 1
		if m.cursor < last {
			m.commit()
			m.cursor++
		} else if msg.String() == "tab" {
			// Wrap around.
			m.commit()
			m.cursor = 0
		}
		m.syncInput()
		return m, nil

	case "enter":
		if len(m.fields) == 0 {
			return m, nil
		}
		f := &m.fields[m.cursor]
		if f.Kind == kindBool {
			f.Value = boolToggle(f.Value)
			m.apply(*f)
			m.refreshFields()
			m.rebuildList()
			return m, nil
		}
		m.commit()
		if m.cursor < len(m.fields)-1 {
			m.cursor++
		}
		m.syncInput()
		return m, nil
	}

	if len(m.fields) > 0 && m.fields[m.cursor].Kind != kindBool {
		var cmd tea.Cmd
		m.ti, cmd = m.ti.Update(msg)
		return m, cmd
	}
	return m, nil
}

// ---------- Logic helpers ----------

func boolToggle(v string) string {
	if v == "true" {
		return "false"
	}
	return "true"
}

func (m *configModel) syncInput() {
	if len(m.fields) == 0 {
		return
	}
	f := m.fields[m.cursor]
	if f.Kind != kindBool {
		m.ti.SetValue(f.Value)
		m.ti.Focus()
	} else {
		m.ti.Blur()
	}
}

// commit writes the current text-input value back to the active field and
// applies it to the token, then refreshes the list to show the change.
func (m *configModel) commit() {
	if len(m.fields) == 0 {
		return
	}
	f := &m.fields[m.cursor]
	if f.Kind != kindBool {
		f.Value = strings.TrimSpace(m.ti.Value())
		m.apply(*f)
		m.refreshFields()
		m.rebuildList()
	}
}

func (m *configModel) refreshFields() {
	if m.item.Index < len(m.tokens) {
		m.fields = fieldsFor(m.tokens[m.item.Index])
	}
}

func (m *configModel) apply(f editorField) {
	if m.item.Index >= len(m.tokens) {
		return
	}
	t := &m.tokens[m.item.Index]
	switch f.Key {
	case "fg":
		t.Color = f.Value
	case "to":
		t.To = f.Value
	case "bold":
		t.Bold = f.Value == "true"
	case "italic":
		t.Italic = f.Value == "true"
	}
}

func (m *configModel) rebuildList() {
	items := make([]list.Item, len(m.tokens))
	for i, t := range m.tokens {
		items[i] = themeItem{Index: i, Name: t.Name, Token: t}
	}
	m.list.SetItems(items)
}

// save commits the current field, builds renderers from the token slice,
// and writes them to disk using SaveRenderersAs (no global mutation).
func (m *configModel) save() {
	m.commit()
	rm := tokensToRenderers(m.tokens)
	if err := SaveRenderersAs(rm); err != nil {
		m.setStatus("✗ Failed to save: "+err.Error(), true)
		return
	}
	// Also update the live global so subsequent colorize calls use the new theme.
	setRenderers(rm)
	m.setStatus("✓ Styles saved", false)
}

// tokensToRenderers compiles the TUI token slice into a renderer map without
// touching the global Renderers variable.
func tokensToRenderers(tokens []tokenStyle) map[string]Renderer {
	cfgs := make(map[string]StyleConfig, len(tokens))
	for _, t := range tokens {
		cfgs[t.RendererKey] = StyleConfig{
			Foreground: t.Color,
			To:         t.To,
			Bold:       t.Bold,
			Italic:     t.Italic,
		}
	}
	return buildRenderers(cfgs)
}

// colorizeWithTokens renders PLACEHOLDER using a renderer map built from
// tokens, without touching the global Renderers variable.
func colorizeWithTokens(tokens []tokenStyle) string {
	rm := tokensToRenderers(tokens)
	lines := strings.Split(PLACEHOLDER, "\n")
	var b strings.Builder
	b.Grow(len(PLACEHOLDER) + len(lines)*4)
	for i, line := range lines {
		b.WriteString(renderLineWith(rm, line))
		if i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// renderLineWith is identical to renderStyledLine but dispatches through a
// provided renderer map instead of the global one.
func renderLineWith(rm map[string]Renderer, line string) string {
	if strings.TrimSpace(line) == "" {
		return line
	}
	renderFn := func(t Token, text string) string {
		key := tokenKey(t)
		if r, ok := rm[key]; ok {
			return r.RenderFunc(text)
		}
		return text
	}
	spans := parseLineWithSpans(line)
	if len(spans) == 0 {
		return line
	}
	var b strings.Builder
	b.Grow(len(line) * 2)
	last := 0
	for _, sp := range spans {
		if sp.Start > last {
			b.WriteString(line[last:sp.Start])
		}
		b.WriteString(renderFn(sp.Type, sp.Text))
		last = sp.End
	}
	if last < len(line) {
		b.WriteString(line[last:])
	}
	return b.String()
}

// tokenKey maps a Token constant to its renderer map key.
func tokenKey(t Token) string {
	switch t {
	case FLAGS:
		return "flagStyle"
	case ANGLES:
		return "angleStyle"
	case BRACKETS:
		return "bracketStyle"
	case SUBCOMMANDS:
		return "subcommandStyle"
	case QUOTED:
		return "quotedStyle"
	case LABEL:
		return "labelStyle"
	case LABEL_VALUE:
		return "labelValueStyle"
	case SECTION:
		return "sectionStyle"
	case DESCRIPTION:
		return "descStyle"
	default:
		return "defaultTextStyle"
	}
}

func (m *configModel) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsErr = isErr
}

func (m *configModel) clearStatus() {
	m.statusMsg = ""
	m.statusIsErr = false
}

func (m *configModel) paneDims() (w, h int) {
	w = (m.width - 6) / 2
	h = m.height - 6
	if h < 10 {
		h = 10
	}
	return
}

// ---------- Fields ----------

func fieldsFor(t tokenStyle) []editorField {
	return []editorField{
		{Key: "fg", Label: "Foreground Hex", Kind: kindString, Value: t.Color},
		{Key: "to", Label: "Gradient Target", Kind: kindString, Value: t.To},
		{Key: "bold", Label: "Bold", Kind: kindBool, Value: fmt.Sprintf("%v", t.Bold)},
		{Key: "italic", Label: "Italic", Kind: kindBool, Value: fmt.Sprintf("%v", t.Italic)},
	}
}

func isColorField(key string) bool {
	return key == "fg" || key == "to"
}

// ---------- View ----------

func (m *configModel) View() string {
	if m.width == 0 {
		return "\n  Initializing…"
	}

	pw, ph := m.paneDims()

	leftActive := m.state == stateList
	leftBorder := borderInactive
	if leftActive {
		leftBorder = borderActive
	}
	left := basePaneStyle.Width(pw).Height(ph).BorderForeground(leftBorder).Render(m.list.View())

	rightActive := m.state == stateEdit
	rightBorder := borderInactive
	if rightActive {
		rightBorder = borderActive
	}
	right := basePaneStyle.Width(pw).Height(ph).BorderForeground(rightBorder).
		Render(m.viewRight())

	header := m.renderHeader()
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	status := m.renderStatus()
	footer := m.viewFooter()

	return lipgloss.JoinVertical(lipgloss.Left, header, body, status, footer)
}

func (m *configModel) renderHeader() string {
	title := headerStyle.Render("  ColoredHelp · Theme Designer")
	hint := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFF9")).
		Background(primaryColor).
		Padding(0, 2).
		Render("ctrl+s save  •  q quit")
	gap := m.width - lipgloss.Width(title) - lipgloss.Width(hint)
	if gap < 0 {
		gap = 0
	}
	fill := lipgloss.NewStyle().Background(primaryColor).Render(strings.Repeat(" ", gap))
	return title + fill + hint
}

func (m *configModel) renderStatus() string {
	if m.statusMsg == "" {
		return ""
	}
	col := successColor
	if m.statusIsErr {
		col = errorColor
	}
	return statusStyle.Foreground(col).Render(m.statusMsg)
}

func (m *configModel) viewRight() string {
	switch m.state {
	case stateEdit:
		return m.viewEditor()
	default:
		return m.viewPreview()
	}
}

// viewPreview renders the PLACEHOLDER text with the current (possibly
// unsaved) token styles and shows a colour detail panel below.
func (m *configModel) viewPreview() string {
	pw, _ := m.paneDims()
	inner := pw - 4

	var sb strings.Builder

	sb.WriteString(sectionLabelStyle.Width(inner).Render("LIVE PREVIEW") + "\n\n")
	sb.WriteString(colorizeWithTokens(m.tokens))
	sb.WriteString("\n")

	// If an item is selected in the list, show its colour details.
	if sel, ok := m.list.SelectedItem().(themeItem); ok {
		t := m.tokens[sel.Index]
		sb.WriteString("\n" + sectionLabelStyle.Width(inner).Render("SELECTED: "+t.Name) + "\n\n")
		if t.Color != "" {
			sb.WriteString("  FG  " + colorSwatch(t.Color) + "  " + t.Color + "\n")
		}
		if t.To != "" {
			sb.WriteString("  →   " + colorSwatch(t.To) + "  " + t.To + "\n")
		}
		attrs := []string{}
		if t.Bold {
			attrs = append(attrs, "bold")
		}
		if t.Italic {
			attrs = append(attrs, "italic")
		}
		if len(attrs) > 0 {
			sb.WriteString("  " + dimStyle.Render(strings.Join(attrs, ", ")) + "\n")
		}
	}

	return sb.String()
}

func (m *configModel) viewEditor() string {
	pw, _ := m.paneDims()
	inner := pw - 4

	var sb strings.Builder

	t := m.tokens[m.item.Index]
	sb.WriteString(subTitleStyle.Render("Inspector") + "  " +
		lipgloss.NewStyle().Foreground(textColor).Bold(true).Render(t.Name) + "\n\n")

	// Show a rendered sample of the current token.
	sample := renderTokenSample(t)
	sb.WriteString("  " + sample + "\n\n")

	sb.WriteString(sectionLabelStyle.Width(inner).Render("PROPERTIES") + "\n\n")

	for i, f := range m.fields {
		isActive := i == m.cursor

		glyph := noGlyph
		if isActive {
			glyph = cursorGlyph + " "
		}

		label := propLabelStyle.Render(f.Label)

		var val string
		switch {
		case isActive && f.Kind != kindBool:
			val = inputBorderStyle.Render(m.ti.View())
		case f.Kind == kindBool:
			if f.Value == "true" {
				val = lipgloss.NewStyle().Foreground(successColor).Bold(true).Render("● on") +
					dimStyle.Render("  (Enter)")
			} else {
				val = dimStyle.Render("○ off  (Enter)")
			}
		default:
			if f.Value == "" {
				val = dimStyle.Render("—")
			} else if isColorField(f.Key) {
				val = propValueStyle.Render(f.Value) + "  " + colorSwatch(f.Value)
			} else {
				val = propValueStyle.Render(f.Value)
			}
		}

		row := glyph + label + " " + val
		if isActive {
			row = activeRowStyle.Render(row)
		}
		sb.WriteString(row + "\n\n")
	}

	// Divider + preview
	sb.WriteString(dimStyle.Render(strings.Repeat("─", inner)) + "\n\n")
	sb.WriteString(sectionLabelStyle.Width(inner).Render("PREVIEW") + "\n\n")
	sb.WriteString(colorizeWithTokens(m.tokens))

	return sb.String()
}

func (m *configModel) viewFooter() string {
	var keys []string
	switch m.state {
	case stateList:
		keys = []string{
			kh("↑/↓", "navigate"),
			kh("/", "filter"),
			kh("Enter", "edit"),
			kh("ctrl+s", "save"),
			kh("q", "quit"),
		}
	case stateEdit:
		keys = []string{
			kh("↑/↓ Tab", "move"),
			kh("Enter", "commit/toggle"),
			kh("Esc", "back"),
			kh("ctrl+s", "save"),
		}
	}
	sep := dimStyle.Render("  │  ")
	return lipgloss.NewStyle().PaddingLeft(2).Foreground(dimColor).Render(strings.Join(keys, sep))
}

func kh(key, label string) string {
	k := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFF")).
		Background(lipgloss.Color("#3C3C5A")).
		Padding(0, 1).
		Render(key)
	return k + " " + dimStyle.Render(label)
}

// ---------- Visual helpers ----------

func colorSwatch(hex string) string {
	hex = strings.TrimSpace(hex)
	if hex == "" {
		return ""
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(hex)).
		Foreground(lipgloss.Color(hex)).
		Render("  ██  ")
}

// renderTokenSample renders the word "example" using a single token's style
// so the inspector shows a live coloured preview without touching globals.
func renderTokenSample(t tokenStyle) string {
	cfg := StyleConfig{
		Foreground: t.Color,
		To:         t.To,
		Bold:       t.Bold,
		Italic:     t.Italic,
	}
	return buildRenderFunc(cfg)("example text")
}
