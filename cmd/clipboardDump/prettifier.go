package clipboarddump

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

// voidElements is the set of HTML void elements that must not have a closing tag.
// https://html.spec.whatwg.org/multipage/syntax.html#void-elements
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// tryPrettify attempts to format text based on the output path's extension and
// content sniffing. It returns the original text unchanged if no formatter matches
// or if formatting fails, so callers can always use the return value safely.
//
// Supported formats: JSON, HTML/HTM, XML.
func tryPrettify(text string, path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	trimmed := strings.TrimSpace(text)

	if len(trimmed) == 0 {
		return text
	}

	// ── JSON ─────────────────────────────────────────────────────────────────
	// Match by extension, or by content: both objects ({) and arrays ([) are
	// valid top-level JSON values.
	isJSONExt := ext == ".json" || ext == ".jsonc"
	isJSONContent := trimmed[0] == '{' || trimmed[0] == '['
	if isJSONExt || isJSONContent {
		var buf bytes.Buffer
		if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
			return buf.String()
		}
		// If indent fails the content is not valid JSON; fall through.
	}

	// ── HTML ─────────────────────────────────────────────────────────────────
	if ext == ".html" || ext == ".htm" || (ext == "" && looksLikeHTML(trimmed)) {
		if result, ok := prettifyHTML(trimmed); ok {
			return result
		}
	}

	// ── XML ──────────────────────────────────────────────────────────────────
	if ext == ".xml" || ext == ".svg" || (ext == "" && looksLikeXML(trimmed)) {
		if result, ok := prettifyXML(trimmed); ok {
			return result
		}
	}

	return text
}

// looksLikeHTML returns true if the text appears to be an HTML document or fragment.
// We require an actual tag opener to avoid treating plain prose as HTML.
func looksLikeHTML(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(s, "<!doctype") ||
		strings.HasPrefix(lower, "<html") ||
		strings.HasPrefix(s, "<head") ||
		strings.HasPrefix(s, "<body") ||
		// Fragment: starts with any tag
		(len(s) > 1 && s[0] == '<' && s[1] != '?') // not XML PI
}

// looksLikeXML returns true if the text appears to be XML (not HTML).
func looksLikeXML(s string) bool {
	return strings.HasPrefix(s, "<?xml") || strings.HasPrefix(s, "<svg")
}

// prettifyHTML parses and re-serialises HTML with indentation.
// For fragments (no <html> root) it detects and strips the synthetic wrapper
// that html.Parse always adds, rendering only the original content.
func prettifyHTML(input string) (string, bool) {
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return "", false
	}

	isFragment := !looksLikeFullHTMLDoc(input)

	var buf bytes.Buffer
	if isFragment {
		// html.Parse wraps fragments in <html><head><body>…</body></html>.
		// Navigate to the body's first child and render from there.
		body := findNode(doc, "body")
		if body == nil {
			body = doc // fallback: render whole tree
		}
		for c := body.FirstChild; c != nil; c = c.NextSibling {
			renderHTMLNode(&buf, c, 0)
		}
	} else {
		renderHTMLNode(&buf, doc, 0)
	}

	result := strings.TrimRight(buf.String(), "\n")
	if result == "" {
		return "", false
	}
	return result, true
}

// looksLikeFullHTMLDoc returns true if input has a <!DOCTYPE> or <html> root.
func looksLikeFullHTMLDoc(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html")
}

// findNode does a depth-first search for the first node with the given tag name.
func findNode(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findNode(c, tag); found != nil {
			return found
		}
	}
	return nil
}

// renderHTMLNode recursively writes a pretty-printed HTML node tree.
func renderHTMLNode(buf *bytes.Buffer, n *html.Node, depth int) {
	indent := strings.Repeat("  ", depth)

	switch n.Type {
	case html.ElementNode:
		buf.WriteString(indent + "<" + n.Data)
		for _, a := range n.Attr {
			// Use HTML-style attribute quoting (double quotes, not Go's %q escaping).
			buf.WriteString(" " + a.Key + `="` + htmlEscapeAttr(a.Val) + `"`)
		}

		if voidElements[n.Data] {
			// Void elements have no children and no closing tag.
			buf.WriteString(" />\n")
			return
		}

		buf.WriteString(">\n")
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderHTMLNode(buf, c, depth+1)
		}
		buf.WriteString(indent + "</" + n.Data + ">\n")

	case html.TextNode:
		content := strings.TrimSpace(n.Data)
		if content != "" {
			buf.WriteString(indent + html.EscapeString(content) + "\n")
		}

	case html.CommentNode:
		buf.WriteString(indent + "<!-- " + strings.TrimSpace(n.Data) + " -->\n")

	case html.DoctypeNode:
		buf.WriteString("<!DOCTYPE " + n.Data + ">\n")

	default:
		// DocumentNode and others: just recurse without adding indentation.
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderHTMLNode(buf, c, depth)
		}
	}
}

// htmlEscapeAttr escapes characters that must be escaped inside HTML attribute values.
func htmlEscapeAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

// prettifyXML re-indents XML using the stdlib encoder.
func prettifyXML(input string) (string, bool) {
	// Decode then re-encode with indentation.
	dec := xml.NewDecoder(strings.NewReader(input))

	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false // malformed XML
		}
		if err := enc.EncodeToken(tok); err != nil {
			return "", false
		}
	}
	if err := enc.Flush(); err != nil {
		return "", false
	}

	result := strings.TrimRight(buf.String(), "\n")

	// Preserve the XML declaration if the original had one.
	if strings.HasPrefix(strings.TrimSpace(input), "<?xml") &&
		!strings.HasPrefix(result, "<?xml") {
		result = `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + result
	}

	return result, true
}

// ── Unused but kept for callers that imported it directly ────────────────────

// renderHTML is the legacy entry point; prefer renderHTMLNode for new code.
func renderHTML(buf *bytes.Buffer, n *html.Node, depth int) {
	renderHTMLNode(buf, n, depth)
}

// formatJSON is a convenience wrapper around json.Indent exposed for tests.
func formatJSON(src string) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(strings.TrimSpace(src)), "", "  "); err != nil {
		return "", fmt.Errorf("invalid JSON: %w", err)
	}
	return buf.String(), nil
}
