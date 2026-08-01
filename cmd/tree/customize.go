package tree

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/spf13/cobra"
)

// ---------- Design System ----------

var (
	// Core palette
	primaryColor   = lipgloss.Color("#874BFD")
	secondaryColor = lipgloss.Color("#F28FAD")
	textColor      = lipgloss.Color("#D9D9D9")
	dimColor       = lipgloss.Color("#626262")
	successColor   = lipgloss.Color("#A8CC8C")
	errorColor     = lipgloss.Color("#E88388")
	warningColor   = lipgloss.Color("#EBCB8B")
	borderActive   = lipgloss.Color("#874BFD")
	borderInactive = lipgloss.Color("#3C3836")
	bgHighlight    = lipgloss.Color("#2A2A37")
	bgSection      = lipgloss.Color("#1E1E2A")

	// Layout
	basePaneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			Padding(0, 1)

	headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFF")).
			Background(primaryColor).
			Padding(0, 3).
			Bold(true)

	subTitleStyle = lipgloss.NewStyle().
			Foreground(primaryColor).
			Bold(true)

	sectionLabelStyle = lipgloss.NewStyle().
				Foreground(dimColor).
				Background(bgSection).
				Padding(0, 1).
				Bold(true)

	// Editor rows
	propLabelStyle    = lipgloss.NewStyle().Foreground(dimColor).Width(26)
	propValueStyle    = lipgloss.NewStyle().Foreground(textColor)
	activeRowStyle    = lipgloss.NewStyle().Background(bgHighlight)
	cursorGlyph       = lipgloss.NewStyle().Foreground(secondaryColor).Bold(true).Render("▸")
	inactiveCursorStr = "  "

	// Input
	inputBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(primaryColor).
				Padding(0, 1)

	// Badges
	fileBadge    = lipgloss.NewStyle().Background(lipgloss.Color("#2E4A6E")).Foreground(lipgloss.Color("#7ECBFF")).Padding(0, 1).Render("FILE")
	folderBadge  = lipgloss.NewStyle().Background(lipgloss.Color("#3A2E5A")).Foreground(primaryColor).Padding(0, 1).Render("DIR")
	excludeBadge = lipgloss.NewStyle().Background(lipgloss.Color("#4A2E2E")).Foreground(errorColor).Padding(0, 1).Render("EXCL")
	branchBadge  = lipgloss.NewStyle().Background(lipgloss.Color("#2E4A3A")).Foreground(successColor).Padding(0, 1).Render("BRANCH")

	// Notifications
	statusStyle = lipgloss.NewStyle().Padding(0, 1)
)

// ---------- TUI State ----------

type viewState int

const (
	stateList viewState = iota
	stateEdit
	stateAddExclude
)

type editableKind int

const (
	kindString editableKind = iota
	kindBool
	kindCount // accepts "auto" or integer
)

// ---------- List Item ----------

type themeItem struct {
	ID         string
	Label      string
	IsFolder   bool
	IsExclude  bool
	IsBranch   bool
	Index      int
	RawName    string
	ConfigName string
}

func (t themeItem) Title() string {
	badge := fileBadge
	switch {
	case t.IsBranch:
		badge = branchBadge
	case t.IsExclude && t.IsFolder:
		badge = excludeBadge + " " + folderBadge
	case t.IsExclude:
		badge = excludeBadge
	case t.IsFolder:
		badge = folderBadge
	}
	return badge + " " + t.Label
}

func (t themeItem) Description() string {
	switch {
	case t.IsBranch:
		return "branch connector style"
	case t.IsExclude:
		return "exclusion rule"
	default:
		return "style rule · " + t.ID
	}
}

func (t themeItem) FilterValue() string { return t.Label + " " + t.ID }

// ---------- Editor Field ----------

type editorField struct {
	Key   string
	Label string
	Kind  editableKind
	Value string
}

// ---------- Model ----------

type configModel struct {
	mgr *Manager

	list   list.Model
	ti     textinput.Model
	state  viewState
	item   themeItem
	fields []editorField
	cursor int

	addingIsFolder bool
	statusMsg      string
	statusIsError  bool

	width  int
	height int
}

// ---------- Cobra Command ----------

var ConfigCmd = &cobra.Command{
	Use:   "config",
	Short: "Design your own theme in an interactive UI",
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr, err := NewManager()
		if err != nil {
			return err
		}
		if err := mgr.Load(); err != nil {
			fmt.Println("warning: failed to load custom theme:", err)
		}
		p := tea.NewProgram(initialModel(mgr), tea.WithAltScreen())
		_, err = p.Run()
		return err
	},
}

// ---------- Initialisation ----------

func initialModel(mgr *Manager) *configModel {
	m := &configModel{
		mgr:   mgr,
		state: stateList,
	}

	// List delegate
	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(primaryColor).
		BorderLeftForeground(primaryColor)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(dimColor).
		BorderLeftForeground(primaryColor)
	delegate.Styles.NormalTitle = delegate.Styles.NormalTitle.Foreground(textColor)
	delegate.Styles.NormalDesc = delegate.Styles.NormalDesc.Foreground(dimColor)
	delegate.ShowDescription = true

	m.list = list.New([]list.Item{}, delegate, 0, 0)
	m.list.Title = "Theme Elements"
	m.list.Styles.Title = lipgloss.NewStyle().
		Background(primaryColor).
		Foreground(lipgloss.Color("#FFF")).
		Padding(0, 1).
		Bold(true)
	m.list.SetShowStatusBar(true)
	m.list.SetFilteringEnabled(true)
	m.list.SetShowHelp(false)

	// Text input
	m.ti = textinput.New()
	m.ti.Prompt = "  "
	m.ti.PromptStyle = lipgloss.NewStyle().Foreground(secondaryColor)
	m.ti.TextStyle = lipgloss.NewStyle().Foreground(textColor)
	m.ti.Cursor.Style = lipgloss.NewStyle().Foreground(secondaryColor).Bold(true)
	m.ti.CharLimit = 128

	m.rebuildList()
	return m
}

func (m *configModel) Init() tea.Cmd {
	return textinput.Blink
}

// ---------- Update ----------

func (m *configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		paneW, paneH := m.paneDims()
		m.list.SetSize(paneW-4, paneH-4)
		return m, nil

	case tea.KeyMsg:
		m.statusMsg = "" // clear on any key

		k := msg.String()

		if k == "ctrl+c" {
			return m, tea.Quit
		}
		if k == "ctrl+s" {
			if err := m.mgr.SaveCustomStyles(); err != nil {
				m.setStatus("✗ Failed to save: "+err.Error(), true)
			} else {
				m.setStatus("✓ Styles saved successfully", false)
			}
			return m, nil
		}

		switch m.state {
		case stateList:
			return m.updateList(msg)
		case stateEdit:
			return m.updateEdit(msg)
		case stateAddExclude:
			return m.updateAddExclude(msg)
		}
	}

	return m, cmd
}

// ---------- Sub-Update Handlers ----------

func (m *configModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit

	case "enter":
		if sel, ok := m.list.SelectedItem().(themeItem); ok {
			m.item = sel
			m.fields = fieldsForItem(m, sel)
			m.cursor = 0
			m.state = stateEdit
			m.syncTextInput()
		}
		return m, nil

	case "a":
		m.state = stateAddExclude
		m.addingIsFolder = false
		m.ti.SetValue("")
		m.ti.Placeholder = "e.g. *.log  or  node_modules"
		m.ti.Focus()
		return m, textinput.Blink

	case "A":
		m.state = stateAddExclude
		m.addingIsFolder = true
		m.ti.SetValue("")
		m.ti.Placeholder = "e.g. .git  or  dist"
		m.ti.Focus()
		return m, textinput.Blink

	case "d":
		if sel, ok := m.list.SelectedItem().(themeItem); ok && sel.IsExclude {
			m.deleteExclude(sel)
			m.rebuildList()
			m.setStatus("Deleted rule: "+sel.RawName, false)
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
			m.commitCurrentField()
			m.cursor--
			m.syncTextInput()
		}
		return m, nil

	case "down", "tab":
		if m.cursor < len(m.fields)-1 {
			m.commitCurrentField()
			m.cursor++
			m.syncTextInput()
		} else if msg.String() == "tab" {
			// wrap around on tab
			m.commitCurrentField()
			m.cursor = 0
			m.syncTextInput()
		}
		return m, nil

	case "enter":
		if len(m.fields) == 0 {
			return m, nil
		}
		f := &m.fields[m.cursor]
		if f.Kind == kindBool {
			if f.Value == "true" {
				f.Value = "false"
			} else {
				f.Value = "true"
			}
			applyFieldToManager(m, *f)
			m.refreshFields()
			return m, nil
		}
		m.commitCurrentField()
		if m.cursor < len(m.fields)-1 {
			m.cursor++
		}
		m.syncTextInput()
		return m, nil
	}

	// Pipe keypresses into the text input when it's active
	if len(m.fields) > 0 && m.fields[m.cursor].Kind != kindBool {
		var cmd tea.Cmd
		m.ti, cmd = m.ti.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *configModel) updateAddExclude(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.state = stateList
		m.ti.Blur()
		return m, nil

	case "tab":
		m.addingIsFolder = !m.addingIsFolder
		return m, nil

	case "enter":
		pattern := strings.TrimSpace(m.ti.Value())
		if pattern != "" {
			if m.addingIsFolder {
				m.mgr.AddFolderExclude(pattern, MatchRule{Pattern: pattern, Type: "glob"})
			} else {
				m.mgr.AddFileExclude(pattern, MatchRule{Pattern: pattern, Type: "glob"})
			}
			m.rebuildList()
			m.setStatus("✓ Added exclusion: "+pattern, false)
		}
		m.state = stateList
		m.ti.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.ti, cmd = m.ti.Update(msg)
	return m, cmd
}

// ---------- Logic Helpers ----------

func (m *configModel) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsError = isErr
}

func (m *configModel) syncTextInput() {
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

func (m *configModel) commitCurrentField() {
	if len(m.fields) == 0 {
		return
	}
	f := &m.fields[m.cursor]
	if f.Kind != kindBool {
		f.Value = strings.TrimSpace(m.ti.Value())
		applyFieldToManager(m, *f)
		m.refreshFields()
		m.rebuildList()
	}
}

func (m *configModel) refreshFields() {
	m.fields = fieldsForItem(m, m.item)
}

// paneDims returns usable (width, height) per pane.
func (m *configModel) paneDims() (int, int) {
	w := (m.width - 6) / 2
	h := m.height - 6
	if h < 10 {
		h = 10
	}
	return w, h
}

// ---------- View ----------

func (m *configModel) View() string {
	if m.width == 0 {
		return "\n  Initializing…"
	}

	paneW, paneH := m.paneDims()

	// Left pane
	leftActive := m.state == stateList
	leftStyle := basePaneStyle.Width(paneW).Height(paneH).
		BorderForeground(borderInactive)
	if leftActive {
		leftStyle = leftStyle.BorderForeground(borderActive)
	}
	left := leftStyle.Render(m.list.View())

	// Right pane
	rightActive := m.state != stateList
	rightStyle := basePaneStyle.Width(paneW).Height(paneH).
		BorderForeground(borderInactive)
	if rightActive {
		rightStyle = rightStyle.BorderForeground(borderActive)
	}

	var rightContent string
	switch m.state {
	case stateList:
		rightContent = m.viewPreview()
	case stateEdit:
		rightContent = m.viewEditor()
	case stateAddExclude:
		rightContent = m.viewAddExclude()
	}
	right := rightStyle.Render(rightContent)

	// Status bar
	status := m.renderStatus()

	// Header
	header := m.renderHeader()

	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		body,
		status,
		m.viewFooter(),
	)
}

func (m *configModel) renderHeader() string {
	title := headerStyle.Render("  Mini-Utils · Theme Configuration")
	// right-align a tiny hint
	hint := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFF9")).
		Background(primaryColor).
		Padding(0, 2).
		Render("ctrl+s save  •  q quit")
	gap := m.width - lipgloss.Width(title) - lipgloss.Width(hint)
	if gap < 0 {
		gap = 0
	}
	pad := lipgloss.NewStyle().Background(primaryColor).Render(strings.Repeat(" ", gap))
	return title + pad + hint
}

func (m *configModel) renderStatus() string {
	if m.statusMsg == "" {
		return ""
	}
	col := successColor
	if m.statusIsError {
		col = errorColor
	}
	return statusStyle.Foreground(col).Render(m.statusMsg)
}

// ---------- Right Pane Views ----------

func (m *configModel) viewPreview() string {
	paneW, _ := m.paneDims()
	inner := paneW - 4

	sel, ok := m.list.SelectedItem().(themeItem)
	if !ok {
		return lipgloss.NewStyle().
			Foreground(dimColor).
			Padding(2, 2).
			Render("Select an item to preview.")
	}

	var sb strings.Builder

	// ── Section label ──────────────────────────────────
	sb.WriteString(sectionLabelStyle.Width(inner).Render("PREVIEW") + "\n\n")

	cfg := getStyleConfigForItem(m, sel)

	// Rendered sample
	sample := renderSampleFromConfig(cfg)
	sb.WriteString("  " + sample + "\n\n")

	// ── Details ────────────────────────────────────────
	sb.WriteString(sectionLabelStyle.Width(inner).Render("DETAILS") + "\n\n")

	writeDetail := func(label, value string) {
		if value == "" {
			value = lipgloss.NewStyle().Foreground(dimColor).Render("—")
		}
		sb.WriteString(
			propLabelStyle.Render(label) +
				propValueStyle.Render(value) + "\n",
		)
	}

	switch {
	case sel.IsExclude:
		writeDetail("Name", sel.RawName)
		if sel.IsFolder {
			writeDetail("Scope", "Folder")
		} else {
			writeDetail("Scope", "File")
		}
	case sel.IsBranch:
		writeDetail("Element", sel.ConfigName)
		bt := branchTypeForIndex(sel.Index)
		if tr, ok := m.mgr.TreeRenderers[bt]; ok {
			writeDetail("Color", tr.Color)
			sb.WriteString("\n  " + tr.RenderFunc() + " rendered sample\n")
		}
	default:
		writeDetail("Pattern", cfg.Pattern)
		writeDetail("Type", cfg.Type)
		writeDetail("Foreground", cfg.Text.Foreground)
		if cfg.Text.To != "" {
			writeDetail("Gradient →", cfg.Text.To)
			writeDetail("Steps", formatCount(cfg.Text.Count))
		}
		if cfg.Text.Background != "" {
			writeDetail("Background", cfg.Text.Background)
		}
		// Show active text attributes
		attrs := activeAttrs(cfg.Text)
		if len(attrs) > 0 {
			writeDetail("Attributes", strings.Join(attrs, ", "))
		}
		if cfg.Extension != nil {
			sb.WriteString("\n" + sectionLabelStyle.Width(inner).Render("EXTENSION STYLE") + "\n\n")
			writeDetail("Ext Foreground", cfg.Extension.Foreground)
			if cfg.Extension.To != "" {
				writeDetail("Ext Gradient →", cfg.Extension.To)
			}
			if cfg.Extension.Bold {
				writeDetail("Ext Bold", "yes")
			}
		}
	}

	// Color swatches
	if cfg.Text.Foreground != "" || cfg.Text.Background != "" {
		sb.WriteString("\n" + sectionLabelStyle.Width(inner).Render("COLORS") + "\n\n")
		if cfg.Text.Foreground != "" {
			swatch := colorSwatch(cfg.Text.Foreground)
			sb.WriteString("  FG " + swatch + "  " + cfg.Text.Foreground + "\n")
		}
		if cfg.Text.To != "" {
			swatch := colorSwatch(cfg.Text.To)
			sb.WriteString("  →  " + swatch + "  " + cfg.Text.To + "\n")
		}
		if cfg.Text.Background != "" {
			swatch := colorSwatch(cfg.Text.Background)
			sb.WriteString("  BG " + swatch + "  " + cfg.Text.Background + "\n")
		}
	}

	return sb.String()
}

func (m *configModel) viewEditor() string {
	var sb strings.Builder
	paneW, _ := m.paneDims()
	inner := paneW - 4

	// Header
	badge := fileBadge
	if m.item.IsFolder {
		badge = folderBadge
	}
	if m.item.IsBranch {
		badge = branchBadge
	}
	if m.item.IsExclude {
		badge = excludeBadge
	}
	sb.WriteString(subTitleStyle.Render("Inspector") + "  " + badge + "  " +
		lipgloss.NewStyle().Foreground(textColor).Bold(true).Render(m.item.RawName) + "\n\n")

	if len(m.fields) == 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(dimColor).Render("  No editable fields."))
		return sb.String()
	}

	// Group fields by section
	var prevSection string
	for i, f := range m.fields {
		isActive := i == m.cursor
		section := sectionForKey(f.Key)
		if section != prevSection {
			sb.WriteString(sectionLabelStyle.Width(inner).Render(section) + "\n\n")
			prevSection = section
		}

		// Cursor glyph
		cursor := inactiveCursorStr
		if isActive {
			cursor = cursorGlyph + " "
		}

		label := propLabelStyle.Render(f.Label)

		var valueStr string
		switch {
		case isActive && f.Kind != kindBool:
			// Show bordered text input
			valueStr = inputBorderStyle.Render(m.ti.View())
		case f.Kind == kindBool:
			if f.Value == "true" {
				on := lipgloss.NewStyle().Foreground(successColor).Bold(true).Render("● ON")
				hint := lipgloss.NewStyle().Foreground(dimColor).Render("  (Enter to toggle)")
				valueStr = on + hint
			} else {
				off := lipgloss.NewStyle().Foreground(dimColor).Render("○ off")
				hint := lipgloss.NewStyle().Foreground(dimColor).Render("  (Enter to toggle)")
				valueStr = off + hint
			}
		default:
			val := f.Value
			if val == "" {
				val = lipgloss.NewStyle().Foreground(dimColor).Render("—")
			} else if isColorField(f.Key) {
				swatch := colorSwatch(val)
				val = propValueStyle.Render(val) + "  " + swatch
			} else {
				val = propValueStyle.Render(val)
			}
			valueStr = val
		}

		row := cursor + label + " " + valueStr
		if isActive {
			row = activeRowStyle.Render(row)
		}

		sb.WriteString(row + "\n\n")
	}

	return sb.String()
}

func (m *configModel) viewAddExclude() string {
	var sb strings.Builder

	sb.WriteString(subTitleStyle.Render("Add Exclusion Rule") + "\n\n")

	// Target toggle
	fileLabel := lipgloss.NewStyle().Foreground(dimColor).Render("File")
	dirLabel := lipgloss.NewStyle().Foreground(dimColor).Render("Folder")
	if m.addingIsFolder {
		dirLabel = lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render("Folder")
	} else {
		fileLabel = lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render("File")
	}

	sb.WriteString(
		propLabelStyle.Render("Target:") +
			"  " + fileLabel + "  /  " + dirLabel +
			"  " + lipgloss.NewStyle().Foreground(dimColor).Render("← Tab") +
			"\n\n",
	)

	sb.WriteString(propLabelStyle.Render("Pattern:") + "\n\n")
	sb.WriteString(inputBorderStyle.Render(m.ti.View()) + "\n\n")

	// Hint
	target := "file"
	if m.addingIsFolder {
		target = "folder"
	}
	sb.WriteString(lipgloss.NewStyle().Foreground(dimColor).Render(
		fmt.Sprintf("  Glob or regex pattern for %s names.\n  Leave blank and press Enter to cancel.", target),
	))

	return sb.String()
}

func (m *configModel) viewFooter() string {
	var keys []string
	switch m.state {
	case stateList:
		keys = []string{
			keyHint("↑/↓", "navigate"),
			keyHint("/", "filter"),
			keyHint("Enter", "edit"),
			keyHint("a", "add file exclude"),
			keyHint("A", "add dir exclude"),
			keyHint("d", "delete exclude"),
			keyHint("ctrl+s", "save"),
			keyHint("q", "quit"),
		}
	case stateEdit:
		keys = []string{
			keyHint("↑/↓ Tab", "move"),
			keyHint("Enter", "commit / toggle"),
			keyHint("Esc", "back"),
			keyHint("ctrl+s", "save"),
		}
	case stateAddExclude:
		keys = []string{
			keyHint("Tab", "toggle file/dir"),
			keyHint("Enter", "add"),
			keyHint("Esc", "cancel"),
		}
	}
	footer := strings.Join(keys, lipgloss.NewStyle().Foreground(dimColor).Render("  │  "))
	return lipgloss.NewStyle().PaddingLeft(2).Foreground(dimColor).Render(footer)
}

func keyHint(key, label string) string {
	k := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFF")).
		Background(lipgloss.Color("#3C3C5A")).
		Padding(0, 1).
		Render(key)
	l := lipgloss.NewStyle().Foreground(dimColor).Render(label)
	return k + " " + l
}

// ---------- List Management ----------

func (m *configModel) rebuildList() {
	var items []list.Item
	for idx, r := range m.mgr.FileRenderers {
		items = append(items, themeItem{
			ID: fmt.Sprintf("file:%s", r.Name), Label: r.Name,
			IsFolder: false, Index: idx, RawName: r.Name, ConfigName: r.Name,
		})
	}
	for idx, r := range m.mgr.FolderRenderers {
		items = append(items, themeItem{
			ID: fmt.Sprintf("folder:%s", r.Name), Label: r.Name,
			IsFolder: true, Index: idx, RawName: r.Name, ConfigName: r.Name,
		})
	}
	for idx, e := range m.mgr.FileExcludes {
		items = append(items, themeItem{
			ID: fmt.Sprintf("exclude:file:%s", e.Name), Label: e.Name,
			IsFolder: false, IsExclude: true, Index: idx, RawName: e.Name, ConfigName: e.Name,
		})
	}
	for idx, e := range m.mgr.FolderExcludes {
		items = append(items, themeItem{
			ID: fmt.Sprintf("exclude:dir:%s", e.Name), Label: e.Name,
			IsFolder: true, IsExclude: true, Index: idx, RawName: e.Name, ConfigName: e.Name,
		})
	}
	branchNames := []string{"splitNode", "connectorHorizontal", "connectorVertical", "endNode"}
	for idx, bn := range branchNames {
		items = append(items, themeItem{
			ID: fmt.Sprintf("branch:%s", bn), Label: bn,
			IsBranch: true, Index: idx, RawName: bn, ConfigName: bn,
		})
	}
	m.list.SetItems(items)
}

func (m *configModel) deleteExclude(it themeItem) {
	if !it.IsExclude {
		return
	}
	if it.IsFolder && it.Index >= 0 && it.Index < len(m.mgr.FolderExcludes) {
		m.mgr.FolderExcludes = append(m.mgr.FolderExcludes[:it.Index], m.mgr.FolderExcludes[it.Index+1:]...)
	} else if !it.IsFolder && it.Index >= 0 && it.Index < len(m.mgr.FileExcludes) {
		m.mgr.FileExcludes = append(m.mgr.FileExcludes[:it.Index], m.mgr.FileExcludes[it.Index+1:]...)
	}
}

// ---------- Field/Manager Helpers ----------

func sectionForKey(key string) string {
	switch key {
	case "pattern", "type":
		return "MATCH RULE"
	case "fg", "to", "count", "bg":
		return "COLORS & GRADIENT"
	case "bold", "italic":
		return "TEXT STYLE"
	case "ext_fg", "ext_to", "ext_bold":
		return "EXTENSION STYLE"
	case "branch_color", "color":
		return "BRANCH COLOR"
	default:
		return "OPTIONS"
	}
}

func branchTypeForIndex(idx int) BranchType {
	switch idx {
	case 0:
		return SplitNode
	case 1:
		return ConnectorHorizontal
	case 2:
		return ConnectorVertical
	default:
		return EndNode
	}
}

func activeAttrs(cfg TextConfig) []string {
	var out []string
	if cfg.Bold {
		out = append(out, "bold")
	}
	if cfg.Italic {
		out = append(out, "italic")
	}
	if cfg.Underline {
		out = append(out, "underline")
	}
	if cfg.Strikethrough {
		out = append(out, "strikethrough")
	}
	if cfg.Faint {
		out = append(out, "faint")
	}
	if cfg.Blink {
		out = append(out, "blink")
	}
	if cfg.Reverse {
		out = append(out, "reverse")
	}
	return out
}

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

func isColorField(key string) bool {
	return strings.Contains(key, "fg") ||
		strings.Contains(key, "bg") ||
		strings.Contains(key, "to") ||
		strings.Contains(key, "color")
}

func formatCount(c Count) string {
	if !c.Set {
		return ""
	}
	if c.Auto {
		return "auto"
	}
	return strconv.Itoa(c.Number)
}

func fieldsForItem(m *configModel, it themeItem) []editorField {
	if it.IsBranch {
		col := ""
		switch it.Index {
		case 0:
			col = m.mgr.defaultTheme.Branches.SplitNode
		case 1:
			col = m.mgr.defaultTheme.Branches.ConnectorHorizontal
		case 2:
			col = m.mgr.defaultTheme.Branches.ConnectorVertical
		case 3:
			col = m.mgr.defaultTheme.Branches.EndNode
		}
		return []editorField{
			{Key: "branch_color", Label: "Hex Color", Kind: kindString, Value: col},
		}
	}

	if it.IsExclude {
		var mr MatchRule
		if it.IsFolder && it.Index < len(m.mgr.FolderExcludes) {
			mr = m.mgr.FolderExcludes[it.Index].Rule
		} else if !it.IsFolder && it.Index < len(m.mgr.FileExcludes) {
			mr = m.mgr.FileExcludes[it.Index].Rule
		}
		return []editorField{
			{Key: "pattern", Label: "Match Pattern", Kind: kindString, Value: mr.Pattern},
			{Key: "type", Label: "Matcher Type (glob|regex)", Kind: kindString, Value: mr.Type},
		}
	}

	var cfg StyleConfig
	if it.IsFolder && it.Index < len(m.mgr.FolderRenderers) {
		cfg = m.mgr.FolderRenderers[it.Index].Config
	} else if !it.IsFolder && it.Index < len(m.mgr.FileRenderers) {
		cfg = m.mgr.FileRenderers[it.Index].Config
	}

	fields := []editorField{
		{Key: "pattern", Label: "Pattern", Kind: kindString, Value: cfg.Pattern},
		{Key: "type", Label: "Type (glob|regex)", Kind: kindString, Value: cfg.Type},
		{Key: "fg", Label: "Foreground Hex", Kind: kindString, Value: cfg.Text.Foreground},
		{Key: "bg", Label: "Background Hex", Kind: kindString, Value: cfg.Text.Background},
		{Key: "to", Label: "Gradient Target Hex", Kind: kindString, Value: cfg.Text.To},
		{Key: "count", Label: "Gradient Steps", Kind: kindCount, Value: formatCount(cfg.Text.Count)},
		{Key: "bold", Label: "Bold", Kind: kindBool, Value: fmt.Sprintf("%v", cfg.Text.Bold)},
		{Key: "italic", Label: "Italic", Kind: kindBool, Value: fmt.Sprintf("%v", cfg.Text.Italic)},
	}

	if cfg.Extension != nil {
		ext := *cfg.Extension
		fields = append(fields,
			editorField{Key: "ext_fg", Label: "Ext Foreground Hex", Kind: kindString, Value: ext.Foreground},
			editorField{Key: "ext_to", Label: "Ext Gradient Target", Kind: kindString, Value: ext.To},
			editorField{Key: "ext_bold", Label: "Ext Bold", Kind: kindBool, Value: fmt.Sprintf("%v", ext.Bold)},
		)
	} else {
		fields = append(fields,
			editorField{Key: "ext_fg", Label: "Add Extension Color", Kind: kindString, Value: ""},
		)
	}

	return fields
}

func applyFieldToManager(m *configModel, f editorField) {
	it := m.item

	if it.IsBranch {
		bt := branchTypeForIndex(it.Index)
		switch it.Index {
		case 0:
			m.mgr.defaultTheme.Branches.SplitNode = f.Value
		case 1:
			m.mgr.defaultTheme.Branches.ConnectorHorizontal = f.Value
		case 2:
			m.mgr.defaultTheme.Branches.ConnectorVertical = f.Value
		case 3:
			m.mgr.defaultTheme.Branches.EndNode = f.Value
		}
		if tr, ok := m.mgr.TreeRenderers[bt]; ok {
			tr.Color = f.Value
			m.mgr.TreeRenderers[bt] = tr
		}
		return
	}

	if it.IsExclude {
		if it.IsFolder && it.Index < len(m.mgr.FolderExcludes) {
			switch f.Key {
			case "pattern":
				m.mgr.FolderExcludes[it.Index].Rule.Pattern = f.Value
			case "type":
				m.mgr.FolderExcludes[it.Index].Rule.Type = f.Value
			}
		} else if !it.IsFolder && it.Index < len(m.mgr.FileExcludes) {
			switch f.Key {
			case "pattern":
				m.mgr.FileExcludes[it.Index].Rule.Pattern = f.Value
			case "type":
				m.mgr.FileExcludes[it.Index].Rule.Type = f.Value
			}
		}
		return
	}

	var cfg *StyleConfig
	if it.IsFolder && it.Index < len(m.mgr.FolderRenderers) {
		cfg = &m.mgr.FolderRenderers[it.Index].Config
	} else if !it.IsFolder && it.Index < len(m.mgr.FileRenderers) {
		cfg = &m.mgr.FileRenderers[it.Index].Config
	}
	if cfg == nil {
		return
	}

	switch f.Key {
	case "pattern":
		cfg.Pattern = f.Value
	case "type":
		cfg.Type = f.Value
	case "fg":
		cfg.Text.Foreground = f.Value
	case "to":
		cfg.Text.To = f.Value
	case "count":
		parseAndSetCount(&cfg.Text.Count, f.Value)
	case "bg":
		cfg.Text.Background = f.Value
	case "bold":
		cfg.Text.Bold = f.Value == "true"
	case "italic":
		cfg.Text.Italic = f.Value == "true"
	case "ext_fg":
		if strings.TrimSpace(f.Value) == "" {
			cfg.Extension = nil
		} else {
			if cfg.Extension == nil {
				cfg.Extension = &TextConfig{}
			}
			cfg.Extension.Foreground = f.Value
		}
	case "ext_to":
		if cfg.Extension != nil {
			cfg.Extension.To = f.Value
		}
	case "ext_bold":
		if cfg.Extension != nil {
			cfg.Extension.Bold = f.Value == "true"
		}
	}
}

func parseAndSetCount(c *Count, val string) {
	val = strings.TrimSpace(strings.ToLower(val))
	if val == "" {
		*c = Count{}
		return
	}
	if val == "auto" {
		*c = Count{Auto: true, Set: true}
		return
	}
	if n, err := strconv.Atoi(val); err == nil && n >= 0 {
		*c = Count{Number: n, Set: true}
	}
}

func getStyleConfigForItem(m *configModel, it themeItem) StyleConfig {
	if it.IsBranch || it.IsExclude {
		return StyleConfig{}
	}
	if it.IsFolder && it.Index < len(m.mgr.FolderRenderers) {
		return m.mgr.FolderRenderers[it.Index].Config
	}
	if !it.IsFolder && it.Index < len(m.mgr.FileRenderers) {
		return m.mgr.FileRenderers[it.Index].Config
	}
	return StyleConfig{}
}

// ---------- Preview Renderers ----------

func renderSampleFromConfig(cfg StyleConfig) string {
	const sample = "example.txt"
	if cfg.Extension != nil {
		lastDot := strings.LastIndex(sample, ".")
		if lastDot == -1 {
			return renderWithTextConfig(cfg.Text, sample)
		}
		nameRendered := renderWithTextConfig(cfg.Text, sample[:lastDot])
		extRendered := renderWithTextConfig(*cfg.Extension, sample[lastDot:])
		return nameRendered + extRendered
	}
	return renderWithTextConfig(cfg.Text, sample)
}

func renderWithTextConfig(cfg TextConfig, text string) string {
	base := lipgloss.NewStyle().
		Bold(cfg.Bold).
		Italic(cfg.Italic).
		Underline(cfg.Underline)
	if cfg.Background != "" {
		base = base.Background(lipgloss.Color(cfg.Background))
	}

	if cfg.Foreground == "" && cfg.To == "" {
		return base.Render(text)
	}
	if cfg.To == "" || cfg.Foreground == cfg.To {
		return base.Foreground(lipgloss.Color(cfg.Foreground)).Render(text)
	}

	runes := []rune(text)
	steps := len(runes)
	if cfg.Count.Set && !cfg.Count.Auto && cfg.Count.Number > 0 {
		steps = cfg.Count.Number
	}
	if steps <= 0 {
		steps = 1
	}

	startC, err1 := colorful.Hex(strings.TrimSpace(cfg.Foreground))
	endC, err2 := colorful.Hex(strings.TrimSpace(cfg.To))
	if err1 != nil || err2 != nil {
		return base.Foreground(lipgloss.Color(cfg.Foreground)).Render(text)
	}

	var b strings.Builder
	for i, ch := range runes {
		pos := 0
		if steps > 1 {
			pos = (i * (steps - 1)) / max(1, len(runes)-1)
		}
		t := float64(pos) / float64(max(1, steps-1))
		col := colorful.Color{
			R: startC.R*(1-t) + endC.R*t,
			G: startC.G*(1-t) + endC.G*t,
			B: startC.B*(1-t) + endC.B*t,
		}.Hex()
		b.WriteString(base.Foreground(lipgloss.Color(col)).Render(string(ch)))
	}
	return b.String()
}

// ---------- Exclude Helpers ----------

func (m *Manager) AddFileExclude(pattern string, rule MatchRule) {
	for i := range m.FileExcludes {
		if m.FileExcludes[i].Name == pattern {
			m.FileExcludes[i].Rule = rule
			return
		}
	}
	re, _ := compileMatchRule(rule)
	m.FileExcludes = append(m.FileExcludes, ExcludeRule{Name: pattern, Rule: rule, Regex: re})
}

func (m *Manager) AddFolderExclude(pattern string, rule MatchRule) {
	for i := range m.FolderExcludes {
		if m.FolderExcludes[i].Name == pattern {
			m.FolderExcludes[i].Rule = rule
			return
		}
	}
	re, _ := compileMatchRule(rule)
	m.FolderExcludes = append(m.FolderExcludes, ExcludeRule{Name: pattern, Rule: rule, Regex: re})
}

func compileMatchRule(r MatchRule) (*regexp.Regexp, error) {
	if strings.ToLower(r.Type) == "regex" && r.Pattern != "" {
		return regexp.Compile(r.Pattern)
	}
	return nil, nil
}
