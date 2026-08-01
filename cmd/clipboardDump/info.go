package clipboarddump

import (
	"bytes"
	"fmt"
	"image"
	"net/http"
	"strings"
	"unicode/utf8"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/Thompson6626/mini-utils/styles"
	"github.com/spf13/cobra"
	"golang.design/x/clipboard"
)

var ClipboardInfoCmd = &cobra.Command{
	Use:   "info",
	Short: "Deep inspection of current clipboard contents",
	Long: `info reports metadata about whatever is currently on the clipboard:
MIME type, byte size, and content-specific details such as line/word/character
counts for text or pixel dimensions for images.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := clipboard.Init(); err != nil {
			return fmt.Errorf("%s: %w", styles.Error("failed to initialize clipboard"), err)
		}

		data, fmtTag, err := readClipboard()
		if err != nil {
			return err
		}

		mimeType := http.DetectContentType(data)
		printField("MIME type", mimeType)
		printField("Raw size", fmt.Sprintf("%s (%d bytes)", humanBytes(len(data)), len(data)))

		if fmtTag == clipboard.FmtText {
			printTextField(data)
		} else {
			printImageField(data)
		}

		return nil
	},
}

// printTextField prints text-specific metadata and a safe preview.
func printTextField(data []byte) {
	text := string(data)

	// Count lines: trailing newline should not add a phantom empty line.
	lineCount := strings.Count(text, "\n")
	if len(text) > 0 && text[len(text)-1] != '\n' {
		lineCount++ // last line has no trailing newline
	}

	wordCount := len(strings.Fields(text))
	runeCount := utf8.RuneCountInString(text)

	fmt.Printf("%s %s\n", styles.Success("📋 Type:"), styles.Info("Text"))
	printField("Lines", fmt.Sprintf("%d", lineCount))
	printField("Words", fmt.Sprintf("%d", wordCount))
	printField("Characters", fmt.Sprintf("%d", runeCount))

	// Build a safe preview that does not cut multi-byte runes.
	const previewRunes = 120
	preview := safeTruncate(text, previewRunes)
	if utf8.RuneCountInString(text) > previewRunes {
		preview += "…"
	}
	// Replace control characters and newlines so the preview stays on one line.
	preview = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if r < 0x20 {
			return '?'
		}
		return r
	}, preview)

	fmt.Printf("%s %s\n", styles.Info("Preview:"), styles.Key(preview))
}

// printImageField prints image-specific metadata.
func printImageField(data []byte) {
	fmt.Printf("%s %s\n", styles.Success("🖼️  Type:"), styles.Info("Image"))

	cfg, imgFmt, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		// Surface the error rather than silently printing nothing.
		fmt.Printf("%s could not decode image config: %v\n", styles.Error("⚠"), err)
		fmt.Println(styles.Info("  (Tip: import the relevant image format decoder if needed)"))
		return
	}

	ratio := 0.0
	if cfg.Height > 0 {
		ratio = float64(cfg.Width) / float64(cfg.Height)
	}

	printField("Format", imgFmt)
	printField("Resolution", fmt.Sprintf("%d × %d px (ratio %.2f)", cfg.Width, cfg.Height, ratio))
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func printField(label, value string) {
	fmt.Printf("%s %s\n", styles.Info(label+":"), value)
}

// safeTruncate returns at most n runes from s without cutting a rune in half.
func safeTruncate(s string, n int) string {
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}

// humanBytes converts a byte count to a human-readable IEC string.
func humanBytes(n int) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := unit, 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
