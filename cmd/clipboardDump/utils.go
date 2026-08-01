package clipboarddump

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	// Register standard image decoders so image.DecodeConfig works for common types.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/Thompson6626/mini-utils/styles"
	"golang.design/x/clipboard"
)

const fileMode = 0o644

// dumpCounter is a per-process monotonic counter used to generate unique
// auto-names for clipboard dumps within a single session (avoids overwriting
// previous dumps when the user runs --watch or dumps multiple times).
var dumpCounter atomic.Int64

// ffmpegPath caches the result of exec.LookPath("ffmpeg") so we only hit
// the filesystem once per process rather than on every conversion call.
var ffmpegPath string
var ffmpegOnce = func() {
	// Resolved lazily on first call to convertStream.
}

// handleText writes clipboard text content to a file or stdout.
//
// Behaviour matrix:
//   - path == ""          → always print to stdout (no file to write)
//   - path != ""          → write to file; also print if --print was given
//   - prettify == true    → format content before output (JSON, HTML, XML)
func handleText(content []byte, path string) error {
	text := string(content)

	if prettify {
		// path may be "" here; tryPrettify handles that gracefully by falling
		// back to content sniffing when there is no extension to guide it.
		text = tryPrettify(text, path)
	}

	// Always print when no output file was specified.
	if path == "" {
		fmt.Println(text)
		return nil
	}

	// --print additionally echoes to stdout without suppressing the file write.
	if printTerminal {
		fmt.Println(text)
	}

	if err := os.WriteFile(path, []byte(text), fileMode); err != nil {
		return fmt.Errorf("%s: %w", styles.Error("failed to write "+path), err)
	}
	fmt.Printf("%s %s\n", styles.Success("✓ Saved text to"), styles.Key(path))
	return nil
}

// handleImage writes clipboard image content to a file.
//
// Priority:
//  1. If --convert is set, convert via ffmpeg and save (ignores auto-ext).
//  2. Otherwise write the raw bytes, appending the detected extension if
//     no extension is present and --no-auto was not given.
func handleImage(content []byte, path string) error {
	detected := detectImageFormat(content)

	// Auto-generate a unique filename when none was provided.
	if path == "" {
		n := dumpCounter.Add(1)
		path = fmt.Sprintf("clip_%s_%d.%s",
			time.Now().Format("20060102_150405"), n, detected)
	}

	if convertTo != "" {
		targetExt := "." + strings.ToLower(convertTo)
		// Replace or append the extension so the output path matches the target format.
		if existing := filepath.Ext(path); existing != "" {
			path = strings.TrimSuffix(path, existing) + targetExt
		} else {
			path += targetExt
		}
		return convertStream(content, path)
	}

	// Append the detected extension only when the path has none and auto is on.
	if autoExt() && filepath.Ext(path) == "" {
		path += "." + detected
	}

	if printTerminal {
		fmt.Printf("%s %s (binary, %s)\n",
			styles.Info("Image:"), humanBytes(len(content)), detected)
	}

	if err := os.WriteFile(path, content, fileMode); err != nil {
		return fmt.Errorf("%s: %w", styles.Error("failed to write "+path), err)
	}
	fmt.Printf("%s %s\n", styles.Success("✓ Saved image to"), styles.Key(path))
	return nil
}

// convertStream pipes image bytes to ffmpeg via stdin and writes the
// converted result to output. It avoids temporary files entirely.
func convertStream(data []byte, output string) error {
	// Resolve ffmpeg once and cache it; surface a clear error if missing.
	if ffmpegPath == "" {
		p, err := exec.LookPath("ffmpeg")
		if err != nil {
			return errors.New(styles.Error(
				"ffmpeg is required for image conversion but was not found in PATH",
			))
		}
		ffmpegPath = p
	}

	// -y      : overwrite output without prompting
	// -i pipe:0 : read from stdin
	// -loglevel error : suppress progress noise; only errors reach stderr
	cmd := exec.Command(ffmpegPath, "-y", "-loglevel", "error", "-i", "pipe:0", output)
	cmd.Stdin = bytes.NewReader(data)

	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s: %s", styles.Error("ffmpeg conversion failed"), msg)
	}

	fmt.Printf("%s %s\n", styles.Success("✓ Converted and saved to"), styles.Key(output))
	return nil
}

// readClipboard returns the current clipboard contents and their format.
//
// Format preference: text is checked before image, because many applications
// (browsers, IDEs, office suites) populate both formats for a single copy
// operation. Preferring text avoids treating copied text as an image when both
// are present.
func readClipboard() ([]byte, clipboard.Format, error) {
	if data := clipboard.Read(clipboard.FmtText); len(data) > 0 {
		return data, clipboard.FmtText, nil
	}
	if data := clipboard.Read(clipboard.FmtImage); len(data) > 0 {
		return data, clipboard.FmtImage, nil
	}
	return nil, -1, fmt.Errorf("%s", styles.Warn("clipboard is empty or contains an unsupported format"))
}

// detectImageFormat attempts to identify the image format from raw bytes.
// Returns "png" as a safe fallback if detection fails.
func detectImageFormat(data []byte) string {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format == "" {
		return "png"
	}
	return format
}
