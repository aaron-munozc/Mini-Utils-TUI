package coloredHelp

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/gamut"
)

const (
	appName        = "coloredhelp"
	customFileName = "custom_styles.json"
)

//go:embed default_styles.json
var embeddedDefaultJSON []byte

// StylesFile is the JSON envelope for a styles map.
type StylesFile struct {
	Styles map[string]StyleConfig `json:"styles"`
}

// StyleConfig holds the raw, serialisable properties for a single token style.
type StyleConfig struct {
	Bold       bool   `json:"bold,omitempty"`
	Italic     bool   `json:"italic,omitempty"`
	Foreground string `json:"foreground,omitempty"`
	To         string `json:"to,omitempty"` // gradient end colour; empty = solid
}

// Renderer pairs a compiled rendering function with the config it was built from.
type Renderer struct {
	RenderFunc TextRenderer
	Config     StyleConfig
}

// TextRenderer is a function that applies a style to a string.
type TextRenderer func(string) string

// renderers is the package-level style map, protected by a RWMutex so that
// concurrent reads (e.g. colorize called from multiple goroutines) are safe,
// and the preview swap in the TUI does not race with background rendering.
var (
	renderersMu sync.RWMutex
	renderers   map[string]Renderer
)

// getRendererOrDefault returns the named renderer, or an identity function
// if the name is not present. Safe for concurrent use.
func getRendererOrDefault(name string) TextRenderer {
	renderersMu.RLock()
	r, ok := renderers[name]
	renderersMu.RUnlock()
	if ok {
		return r.RenderFunc
	}
	return func(s string) string { return s }
}

// Renderers exposes a read-only snapshot of the current renderer map.
// Use this when you need to iterate all renderers (e.g. in SaveCustomStyles).
func Renderers() map[string]Renderer {
	renderersMu.RLock()
	defer renderersMu.RUnlock()
	out := make(map[string]Renderer, len(renderers))
	for k, v := range renderers {
		out[k] = v
	}
	return out
}

// setRenderers atomically replaces the active renderer map.
func setRenderers(m map[string]Renderer) {
	renderersMu.Lock()
	renderers = m
	renderersMu.Unlock()
}

// Init loads styles from the embedded defaults merged with the user's custom
// file, then installs them as the active renderers. Safe to call multiple
// times; only the most recent call wins.
func Init() error {
	m, err := loadStyles()
	if err != nil {
		return fmt.Errorf("failed to load styles: %w", err)
	}
	setRenderers(m)
	return nil
}

// customStylePath returns the path to the user's custom styles file.
// It does NOT create any directories — that is the caller's responsibility.
func customStylePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user config dir: %w", err)
	}
	return filepath.Join(configDir, appName, customFileName), nil
}

// ensureConfigDir creates the app config directory if it does not exist.
func ensureConfigDir() (string, error) {
	path, err := customStylePath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cannot create config dir %q: %w", dir, err)
	}
	return path, nil
}

// loadStyles reads the embedded defaults, merges any valid user overrides,
// and returns the compiled renderer map. Errors in the custom file are
// surfaced as warnings rather than silently swallowed.
func loadStyles() (map[string]Renderer, error) {
	var base StylesFile
	if err := json.Unmarshal(embeddedDefaultJSON, &base); err != nil {
		return nil, fmt.Errorf("could not parse embedded default styles: %w", err)
	}
	if base.Styles == nil {
		base.Styles = make(map[string]StyleConfig)
	}

	path, pathErr := customStylePath()
	if pathErr == nil {
		data, readErr := os.ReadFile(path)
		if readErr == nil {
			var custom StylesFile
			if jsonErr := json.Unmarshal(data, &custom); jsonErr != nil {
				// Surface the error so the user knows their custom file is broken,
				// but continue with defaults so the tool still works.
				fmt.Fprintf(os.Stderr, "warning: custom styles file %q is invalid JSON, using defaults: %v\n", path, jsonErr)
			} else {
				for k, v := range custom.Styles {
					base.Styles[k] = v
				}
			}
		}
		// ReadFile returning an error (file not found) is normal — just use defaults.
	}

	return buildRenderers(base.Styles), nil
}

// buildRenderers compiles a StyleConfig map into a Renderer map.
// It is a pure function with no side effects.
func buildRenderers(configs map[string]StyleConfig) map[string]Renderer {
	result := make(map[string]Renderer, len(configs))
	for name, cfg := range configs {
		result[name] = Renderer{
			RenderFunc: buildRenderFunc(cfg),
			Config:     cfg,
		}
	}
	return result
}

// buildRenderFunc returns a TextRenderer for the given StyleConfig.
// Gradient renderers capture their colours by value to avoid closure aliasing.
func buildRenderFunc(cfg StyleConfig) TextRenderer {
	base := lipgloss.NewStyle().Bold(cfg.Bold).Italic(cfg.Italic)

	fg := strings.TrimSpace(cfg.Foreground)
	to := strings.TrimSpace(cfg.To)

	if fg != "" && to != "" && fg != to {
		// Gradient: blend fg → to across the rune length of the text.
		// Both colour values are captured here, not as loop variables.
		startColor := lipgloss.Color(fg)
		endColor := lipgloss.Color(to)
		baseCapture := base // capture by value

		return func(text string) string {
			runes := []rune(text)
			n := len(runes)
			if n == 0 {
				return text
			}

			blended := gamut.Blends(startColor, endColor, n)
			var b strings.Builder
			b.Grow(n * 8)
			for i, r := range runes {
				cf, ok := colorful.MakeColor(blended[i%len(blended)])
				if !ok {
					b.WriteString(baseCapture.Render(string(r)))
					continue
				}
				b.WriteString(baseCapture.Foreground(lipgloss.Color(cf.Hex())).Render(string(r)))
			}
			return b.String()
		}
	}

	// Solid colour (or no colour at all).
	if fg != "" {
		base = base.Foreground(lipgloss.Color(fg))
	}
	baseCapture := base
	return func(text string) string {
		return baseCapture.Render(text)
	}
}

// SaveCustomStyles persists the current renderer configs to the user's custom
// styles file, creating the directory if necessary.
func SaveCustomStyles() error {
	path, err := ensureConfigDir()
	if err != nil {
		return err
	}

	snap := Renderers()
	custom := StylesFile{Styles: make(map[string]StyleConfig, len(snap))}
	for name, r := range snap {
		custom.Styles[name] = r.Config
	}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("cannot create custom styles file %q: %w", path, err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(custom); err != nil {
		return fmt.Errorf("failed to encode custom styles: %w", err)
	}
	return nil
}

// SaveRenderersAs is like SaveCustomStyles but saves an explicit renderer map
// rather than the globally-active one. Used by the TUI to persist a preview
// state without affecting the live renderer.
func SaveRenderersAs(m map[string]Renderer) error {
	path, err := ensureConfigDir()
	if err != nil {
		return err
	}

	custom := StylesFile{Styles: make(map[string]StyleConfig, len(m))}
	for name, r := range m {
		custom.Styles[name] = r.Config
	}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("cannot create custom styles file %q: %w", path, err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(custom); err != nil {
		return fmt.Errorf("failed to encode custom styles: %w", err)
	}
	return nil
}
