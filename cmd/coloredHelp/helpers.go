package coloredHelp

import (
	"regexp"
	"sort"
	"strings"
)

// Token represents a semantic category of text found in CLI help output.
type Token int

const (
	SUBCOMMANDS Token = iota + 1
	FLAGS
	DESCRIPTION
	SECTION
	BRACKETS
	ANGLES
	QUOTED
	LABEL
	LABEL_VALUE
)

// TokenSpan pairs a Token type with its byte range in the original line.
type TokenSpan struct {
	Type  Token
	Text  string
	Start int
	End   int
}

// Pre-compiled patterns — compiled once at startup, never per-line.
var (
	// A section header: "Available Commands:", "Flags:", "Examples:", etc.
	// Must be the only non-whitespace content on the line.
	reSection = regexp.MustCompile(`^\s*[A-Z][A-Za-z0-9 _-]*:\s*$`)

	// A key-value label line: "Website: https://..." or "Version: 1.2.3"
	// Capture group 1 = key, group 2 = value.
	reLabel = regexp.MustCompile(`^(\s*\w[\w ]*?):\s+(\S.*)$`)

	// [...] and <...> delimiters (non-greedy, no nesting needed for help text).
	reBracket = regexp.MustCompile(`\[[^\]]+\]`)
	reAngle   = regexp.MustCompile(`<[^>]+>`)

	// Flags: -f or --flag, possibly followed by =value.
	// Use group 1 so we capture only the flag itself, not any leading space.
	reFlag = regexp.MustCompile(`(?:^|\s)(-{1,2}[\w][\w-]*)`)

	// Subcommand column: two or more spaces, an identifier, two or more spaces.
	// Use group 1 to extract just the identifier.
	reSubcommand = regexp.MustCompile(`\s{2,}([a-zA-Z0-9][a-zA-Z0-9_-]+)\s{2,}`)

	// Quoted strings: single or double quotes, not spanning newlines.
	reQuoted = regexp.MustCompile(`["'][^"'\n]*["']`)
)

// colorize applies the current Renderers to every line of output.
// It intentionally does NOT call Init() — callers are responsible for
// ensuring Init() has been called beforehand so we don't re-read the
// file system on every frame / invocation.
func colorize(output string) string {
	lines := strings.Split(output, "\n")
	var b strings.Builder
	b.Grow(len(output) + len(lines)*4) // avoid repeated allocations
	for i, line := range lines {
		b.WriteString(renderStyledLine(line))
		// Split preserves a trailing newline as an empty final element;
		// add newline between elements but not after the last one if it was empty.
		if i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// renderStyledLine tokenises a single line and assembles the styled output.
func renderStyledLine(line string) string {
	if strings.TrimSpace(line) == "" {
		return line // fast path: blank lines need no tokenisation
	}

	tokens := parseLineWithSpans(line)
	if len(tokens) == 0 {
		return line
	}

	var b strings.Builder
	b.Grow(len(line) * 2)
	lastEnd := 0
	for _, tok := range tokens {
		if tok.Start > lastEnd {
			// Unstyled gap between tokens — emit as-is.
			b.WriteString(line[lastEnd:tok.Start])
		}
		b.WriteString(renderToken(tok.Type, tok.Text))
		lastEnd = tok.End
	}
	if lastEnd < len(line) {
		b.WriteString(line[lastEnd:])
	}
	return b.String()
}

// renderToken dispatches a text fragment to the appropriate named renderer.
func renderToken(t Token, text string) string {
	switch t {
	case FLAGS:
		return getRendererOrDefault("flagStyle")(text)
	case ANGLES:
		return getRendererOrDefault("angleStyle")(text)
	case BRACKETS:
		return getRendererOrDefault("bracketStyle")(text)
	case SUBCOMMANDS:
		return getRendererOrDefault("subcommandStyle")(text)
	case QUOTED:
		return getRendererOrDefault("quotedStyle")(text)
	case LABEL:
		return getRendererOrDefault("labelStyle")(text)
	case LABEL_VALUE:
		return getRendererOrDefault("labelValueStyle")(text)
	case SECTION:
		return getRendererOrDefault("sectionStyle")(text)
	case DESCRIPTION:
		return getRendererOrDefault("descStyle")(text)
	default:
		return getRendererOrDefault("defaultTextStyle")(text)
	}
}

// parseLineWithSpans returns a sorted, non-overlapping slice of TokenSpans
// that covers the semantically interesting parts of line.
func parseLineWithSpans(line string) []TokenSpan {
	// ── Section header ────────────────────────────────────────────────────
	if reSection.MatchString(line) {
		trimmed := strings.TrimSpace(line)
		start := strings.Index(line, trimmed)
		return []TokenSpan{{Type: SECTION, Text: trimmed, Start: start, End: start + len(trimmed)}}
	}

	// ── Label line (key: value) ───────────────────────────────────────────
	// Handled as a special case: we emit exactly two spans and return early
	// to avoid re-scanning already-classified text.
	if m := reLabel.FindStringSubmatchIndex(line); m != nil {
		keyStart, keyEnd := m[2], m[3]
		valStart, valEnd := m[4], m[5]
		spans := []TokenSpan{
			{Type: LABEL, Text: line[keyStart:keyEnd], Start: keyStart, End: keyEnd},
			{Type: LABEL_VALUE, Text: line[valStart:valEnd], Start: valStart, End: valEnd},
		}
		// Fill any gap between key and value as DESCRIPTION (the colon + spaces).
		if keyEnd < valStart {
			spans = append(spans, TokenSpan{
				Type:  DESCRIPTION,
				Text:  line[keyEnd:valStart],
				Start: keyEnd,
				End:   valStart,
			})
		}
		sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
		return spans
	}

	// ── General line ──────────────────────────────────────────────────────
	// consumed tracks which byte positions have been claimed by a token.
	consumed := make([]bool, len(line))

	markRange := func(start, end int) {
		for i := start; i < end; i++ {
			consumed[i] = true
		}
	}
	overlaps := func(start, end int) bool {
		for i := start; i < end; i++ {
			if consumed[i] {
				return true
			}
		}
		return false
	}

	var tokens []TokenSpan

	addTokens := func(re *regexp.Regexp, typ Token, subgroup int) {
		for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
			// subgroup == 0 means use the whole match; > 0 uses a capture group.
			var tStart, tEnd int
			if subgroup > 0 && len(m) > subgroup*2+1 && m[subgroup*2] >= 0 {
				tStart, tEnd = m[subgroup*2], m[subgroup*2+1]
			} else {
				tStart, tEnd = m[0], m[1]
			}
			if tEnd > tStart && !overlaps(tStart, tEnd) {
				tokens = append(tokens, TokenSpan{
					Type:  typ,
					Text:  line[tStart:tEnd],
					Start: tStart,
					End:   tEnd,
				})
				markRange(tStart, tEnd)
			}
		}
	}

	// Priority order matters: higher priority patterns run first so they
	// claim their byte ranges before lower-priority patterns can overlap.
	addTokens(reBracket, BRACKETS, 0)
	addTokens(reAngle, ANGLES, 0)
	addTokens(reFlag, FLAGS, 1)             // group 1 = flag text without leading space
	addTokens(reSubcommand, SUBCOMMANDS, 1) // group 1 = identifier only
	addTokens(reQuoted, QUOTED, 0)

	// Remaining unconsumed runs become DESCRIPTION spans.
	start := -1
	for i := 0; i <= len(line); i++ {
		inConsumed := i == len(line) || consumed[i]
		if !inConsumed && start == -1 {
			start = i
		} else if inConsumed && start != -1 {
			tokens = append(tokens, TokenSpan{
				Type:  DESCRIPTION,
				Text:  line[start:i],
				Start: start,
				End:   i,
			})
			start = -1
		}
	}

	sort.Slice(tokens, func(i, j int) bool {
		return tokens[i].Start < tokens[j].Start
	})
	return tokens
}
