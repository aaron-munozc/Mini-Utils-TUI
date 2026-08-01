package tree

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/gamut"
)

const (
	appNameDefault       = "mini-utils"
	themeDirNameDefault  = "tree_themes"
	themeFileNameDefault = "tree_styles.json"
)

//go:embed default_theme.json
var defaultThemeJSON []byte

// Theme represents the JSON structure of a theme file.
type Theme struct {
	Folders  ThemeScope `json:"folders"`
	Files    ThemeScope `json:"files"`
	Branches Branches   `json:"branches"`
}

// Branches contains characters used to draw the tree.
type Branches struct {
	SplitNode           string `json:"splitNode"`
	ConnectorHorizontal string `json:"connectorHorizontal"`
	ConnectorVertical   string `json:"connectorVertical"`
	EndNode             string `json:"endNode"`
}

// ThemeScope groups exclusions and styles for either folders or files.
type ThemeScope struct {
	Exclusions map[string]MatchRule   `json:"exclusions"`
	Styles     map[string]StyleConfig `json:"styles"`
}

// StyleConfig defines how a file or folder should be styled.
type StyleConfig struct {
	MatchRule
	Text TextConfig `json:"text"`
	// Extension styles (optional) used for splitting name and extension.
	Extension *TextConfig `json:"extension,omitempty"`
	// Keep raw fields for backward compatibility with earlier JSON layout
	Pattern string `json:"pattern,omitempty"`
	Type    string `json:"type,omitempty"`
}

// TextConfig contains attributes for styling text.
type TextConfig struct {
	Bold          bool `json:"bold,omitempty"`
	Italic        bool `json:"italic,omitempty"`
	Underline     bool `json:"underline,omitempty"`
	Strikethrough bool `json:"strikethrough,omitempty"`
	Faint         bool `json:"faint,omitempty"`
	Blink         bool `json:"blink,omitempty"`
	Reverse       bool `json:"reverse,omitempty"`

	Foreground string `json:"foreground,omitempty"`
	Background string `json:"background,omitempty"`

	// Gradient options (optional)
	To    string `json:"to,omitempty"`
	Count Count  `json:"count,omitempty"`
}

// MatchRule describes how a file or folder should be matched (glob or regex).
type MatchRule struct {
	Pattern string `json:"pattern,omitempty"`
	Type    string `json:"type,omitempty"`
}

// BranchType enumerates branch characters.
type BranchType int

const (
	ConnectorHorizontal BranchType = iota
	ConnectorVertical
	SplitNode
	EndNode
)

// TextRenderer applies a style to a string.
type TextRenderer func(string) string

// StyleRender TreeStyleRender ties a name and color to a renderer that emits the branch character.
type StyleRender struct {
	Name       string
	RenderFunc func() string
	Color      string
}

// StyleRenderer ties a style configuration with its rendering function and priority.
type StyleRenderer struct {
	Name       string
	RenderFunc TextRenderer
	Config     StyleConfig
	Priority   int32
	Regex      *regexp.Regexp
}

// ExcludeRule represents a rule for excluding a file or folder.
type ExcludeRule struct {
	Name  string
	Rule  MatchRule
	Regex *regexp.Regexp
}

// Manager holds theme-derived renderers and rules. Use a Manager to avoid package-level globals.
type Manager struct {
	AppName   string
	ThemeDir  string
	ThemeFile string

	FolderRenderers []StyleRenderer
	FileRenderers   []StyleRenderer

	FolderExcludes []ExcludeRule
	FileExcludes   []ExcludeRule

	TreeRenderers map[BranchType]StyleRender

	defaultTheme Theme
}

// NewManager constructs a Manager with the embedded default theme.
func NewManager() (*Manager, error) {
	m := &Manager{
		AppName:   appNameDefault,
		ThemeDir:  themeDirNameDefault,
		ThemeFile: themeFileNameDefault,
	}
	if err := json.Unmarshal(defaultThemeJSON, &m.defaultTheme); err != nil {
		return nil, fmt.Errorf("invalid embedded default theme: %w", err)
	}
	return m, nil
}

// Load merges defaults with a user-provided custom theme (when available)
// and builds internal renderer structures.
func (m *Manager) Load() error {
	// Start with default theme
	theme := m.defaultTheme

	if customPath, err := m.customStylePath(); err == nil {
		if data, rErr := os.ReadFile(customPath); rErr == nil {
			var custom Theme
			if uErr := json.Unmarshal(data, &custom); uErr == nil {
				m.mergeTheme(&theme, &custom)
			}
		}
	}

	m.FileRenderers = m.buildStyleRenderers(theme.Files.Styles)
	m.FolderRenderers = m.buildStyleRenderers(theme.Folders.Styles)
	m.FileExcludes = m.buildExcluders(theme.Files.Exclusions)
	m.FolderExcludes = m.buildExcluders(theme.Folders.Exclusions)
	m.TreeRenderers = m.buildBranchRenderers(theme.Branches)

	return nil
}

// SaveCustomStyles writes the current in-memory styles/exclusions back to the user's custom style file.
func (m *Manager) SaveCustomStyles() error {
	custom := Theme{
		Folders: ThemeScope{
			Styles:     make(map[string]StyleConfig),
			Exclusions: make(map[string]MatchRule),
		},
		Files: ThemeScope{
			Styles:     make(map[string]StyleConfig),
			Exclusions: make(map[string]MatchRule),
		},
		Branches: Branches{},
	}

	// Copy current configs into export structure
	for _, r := range m.FolderRenderers {
		custom.Folders.Styles[r.Name] = r.Config
	}
	for _, r := range m.FileRenderers {
		custom.Files.Styles[r.Name] = r.Config
	}
	for _, e := range m.FolderExcludes {
		custom.Folders.Exclusions[e.Name] = e.Rule
	}
	for _, e := range m.FileExcludes {
		custom.Files.Exclusions[e.Name] = e.Rule
	}

	// Export branch colors/characters if available
	if v, ok := m.TreeRenderers[SplitNode]; ok {
		custom.Branches.SplitNode = v.Color
	}
	if v, ok := m.TreeRenderers[EndNode]; ok {
		custom.Branches.EndNode = v.Color
	}
	if v, ok := m.TreeRenderers[ConnectorVertical]; ok {
		custom.Branches.ConnectorVertical = v.Color
	}
	if v, ok := m.TreeRenderers[ConnectorHorizontal]; ok {
		custom.Branches.ConnectorHorizontal = v.Color
	}

	path, err := m.customStylePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("cannot create config dir: %w", err)
	}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("cannot create custom style file: %w", err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(custom); err != nil {
		return fmt.Errorf("failed to write custom styles: %w", err)
	}
	return nil
}

// --- internal helpers ---

func (m *Manager) customStylePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user config dir: %w", err)
	}
	return filepath.Join(configDir, m.AppName, m.ThemeDir, m.ThemeFile), nil
}

func (m *Manager) mergeTheme(base, override *Theme) {
	// merge files and folders styles/exclusions
	for k, v := range override.Files.Styles {
		base.Files.Styles[k] = v
	}
	for k, v := range override.Folders.Styles {
		base.Folders.Styles[k] = v
	}
	for k, v := range override.Files.Exclusions {
		base.Files.Exclusions[k] = v
	}
	for k, v := range override.Folders.Exclusions {
		base.Folders.Exclusions[k] = v
	}

	// merge branches (only override non-empty values)
	if override.Branches.ConnectorHorizontal != "" {
		base.Branches.ConnectorHorizontal = override.Branches.ConnectorHorizontal
	}
	if override.Branches.ConnectorVertical != "" {
		base.Branches.ConnectorVertical = override.Branches.ConnectorVertical
	}
	if override.Branches.SplitNode != "" {
		base.Branches.SplitNode = override.Branches.SplitNode
	}
	if override.Branches.EndNode != "" {
		base.Branches.EndNode = override.Branches.EndNode
	}
}

func (m *Manager) buildExcluders(configs map[string]MatchRule) []ExcludeRule {
	result := make([]ExcludeRule, 0, len(configs))
	for name, cfg := range configs {
		var regex *regexp.Regexp
		if cfg.Type == "regex" && cfg.Pattern != "" {
			if r, err := regexp.Compile(cfg.Pattern); err == nil {
				regex = r
			}
		}
		result = append(result, ExcludeRule{Name: name, Rule: cfg, Regex: regex})
	}
	return result
}

func (m *Manager) buildBranchRenderers(branches Branches) map[BranchType]StyleRender {
	out := make(map[BranchType]StyleRender)

	makeRenderer := func(bt BranchType, name, char, color string) {
		style := lipgloss.NewStyle()
		if color != "" {
			style = style.Foreground(lipgloss.Color(color))
		}
		out[bt] = StyleRender{
			Name: name,
			RenderFunc: func() string {
				return style.Render(char)
			},
			Color: color,
		}
	}

	makeRenderer(ConnectorHorizontal, "connectorHorizontal", "─", branches.ConnectorHorizontal)
	makeRenderer(ConnectorVertical, "connectorVertical", "│", branches.ConnectorVertical)
	makeRenderer(SplitNode, "splitNode", "├", branches.SplitNode)
	makeRenderer(EndNode, "endNode", "└", branches.EndNode)

	return out
}

func (m *Manager) buildStyleRenderers(configs map[string]StyleConfig) []StyleRenderer {
	if len(configs) == 0 {
		return nil
	}

	rendererForText := func(cfg TextConfig) TextRenderer {
		style := lipgloss.NewStyle().
			Bold(cfg.Bold).
			Italic(cfg.Italic).
			Underline(cfg.Underline).
			Strikethrough(cfg.Strikethrough).
			Faint(cfg.Faint).
			Blink(cfg.Blink).
			Reverse(cfg.Reverse)

		if cfg.Background != "" {
			style = style.Background(lipgloss.Color(cfg.Background))
		}

		if cfg.Foreground != "" && cfg.To != "" {
			var steps int

			count := cfg.Count
			if count.Set {
				steps = count.Number
			}

			start := lipgloss.Color(cfg.Foreground)
			end := lipgloss.Color(cfg.To)

			return func(text string) string {
				var b strings.Builder
				runes := []rune(text)

				if count.Auto {
					steps = len(runes)
				}

				colors := gamut.Blends(start, end, steps)

				for i, r := range runes {
					cf, _ := colorful.MakeColor(colors[i%len(colors)])
					colorHex := cf.Hex()
					gradingStyle := style.Foreground(lipgloss.Color(colorHex))
					b.WriteString(gradingStyle.Render(string(r)))
				}
				return b.String()
			}
		}

		if cfg.Foreground != "" {
			style = style.Foreground(lipgloss.Color(cfg.Foreground))
		}

		return func(text string) string { return style.Render(text) }
	}

	out := make([]StyleRenderer, 0, len(configs))
	for name, cfg := range configs {

		if cfg.Pattern == "" && cfg.MatchRule.Pattern != "" {
			cfg.Pattern = cfg.MatchRule.Pattern
		}
		if cfg.Type == "" && cfg.MatchRule.Type != "" {
			cfg.Type = cfg.MatchRule.Type
		}

		if cfg.Pattern == "" {
			continue
		}

		// prepare primary renderer
		baseRenderer := rendererForText(cfg.Text)

		var finalRenderer TextRenderer
		if cfg.Extension != nil {
			// split name on last '.' — more robust than strings.Split(name, '.')
			finalRenderer = func(text string) string {
				lastDot := strings.LastIndex(text, ".")
				if lastDot == -1 {
					return baseRenderer(text)
				}
				namePart := text[:lastDot]
				extPart := text[lastDot+1:]
				var b strings.Builder
				b.WriteString(baseRenderer(namePart))
				b.WriteString(rendererForText(*cfg.Extension)("." + extPart))
				return b.String()
			}
		} else {
			finalRenderer = baseRenderer
		}

		var priority int32
		var compiled *regexp.Regexp
		switch cfg.Type {
		case "glob":
			priority = globSpecificity(cfg.Pattern)
		case "regex":
			if r, err := regexp.Compile(cfg.Pattern); err == nil {
				compiled = r
			} else {
				// skip invalid regex
				continue
			}
		default:
			// unsupported matcher
			continue
		}

		out = append(out, StyleRenderer{
			Name:       name,
			RenderFunc: finalRenderer,
			Config:     cfg,
			Priority:   priority,
			Regex:      compiled,
		})
	}

	return sortRenderers(out)
}

// globSpecificity gives a simple score to patterns: literals increase score, wildcards decrease it.
func globSpecificity(pattern string) int32 {
	var score int32
	for _, r := range pattern {
		switch r {
		case '*', '?', '[', ']', '{', '}':
			score--
		default:
			score += 2
		}
	}
	return score
}

// sortRenderers sorts renderers by priority (descending), then lexicographically by pattern for ties.
func sortRenderers(rs []StyleRenderer) []StyleRenderer {
	sort.Slice(rs, func(i, j int) bool {
		// Tiebreaker on the Pattern if both have the same priority
		if rs[i].Priority == rs[j].Priority {
			return rs[i].Config.Pattern < rs[j].Config.Pattern
		}
		return rs[i].Priority > rs[j].Priority
	})
	return rs
}
