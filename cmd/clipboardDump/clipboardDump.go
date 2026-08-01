package clipboarddump

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Thompson6626/mini-utils/styles"
	"github.com/spf13/cobra"
	"golang.design/x/clipboard"
)

var (
	prettify      bool
	noAutoExt     bool // inverted: flag disables the default-on behaviour
	printTerminal bool
	convertTo     string
	watchMode     bool
)

var Cmd = &cobra.Command{
	Use:     "cbdump [output-file]",
	Aliases: []string{"clipdump", "cbd"},
	Short:   "Advanced clipboard extraction and conversion tool",
	Long: `cbdump reads the clipboard and writes its contents to a file or stdout.

It handles text (with optional JSON/HTML prettification) and images (with optional
format conversion via ffmpeg). In watch mode it monitors clipboard changes and
automatically dumps each new value.`,
	Example: `  mu cbdump data.json --prettify
  mu cbdump image.webp --convert png
  mu cbdump --print
  mu cbdump --watch`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := clipboard.Init(); err != nil {
			// Wrap with %w so callers can unwrap if needed; style only the message.
			return fmt.Errorf("%s: %w", styles.Error("failed to initialize clipboard"), err)
		}

		if watchMode {
			return startWatcher(args)
		}

		return getFromClipboard(args)
	},
}

func init() {
	Cmd.AddCommand(ClipboardInfoCmd)

	f := Cmd.Flags()
	f.BoolVarP(&prettify, "prettify", "p", false, "Prettify JSON/HTML/XML output")
	// Inverted flag: --no-auto disables automatic extension appending.
	// This is cleaner than a --auto flag that defaults to true, which cannot
	// be disabled with a short flag (you'd need --auto=false).
	f.BoolVar(&noAutoExt, "no-auto", false, "Do not automatically append file extension")
	f.BoolVarP(&printTerminal, "print", "t", false, "Also print content to stdout (does not suppress file write)")
	f.StringVarP(&convertTo, "convert", "c", "", "Convert image to format via ffmpeg (e.g. png, webp, jpg)")
	f.BoolVarP(&watchMode, "watch", "w", false, "Watch clipboard for changes and dump each one")
}

// autoExt reports whether automatic extension appending is enabled.
func autoExt() bool { return !noAutoExt }

// startWatcher monitors clipboard changes until interrupted.
// Each unique clipboard event is dispatched to getFromClipboard.
func startWatcher(args []string) error {
	fmt.Println(styles.Warn("👀 Watching clipboard for changes… (Ctrl+C to stop)"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan) // prevent goroutine leak

	textChan := clipboard.Watch(ctx, clipboard.FmtText)
	imgChan := clipboard.Watch(ctx, clipboard.FmtImage)

	// Debounce: some OS clipboard implementations fire both FmtText and
	// FmtImage for the same copy event (e.g. rich text editors on macOS).
	// We coalesce events that arrive within a short window so we don't
	// write the same clipboard content twice.
	const debounce = 80 * time.Millisecond
	var timer *time.Timer
	var pendingLabel string

	flush := func() {
		fmt.Print(styles.Success(pendingLabel))
		if err := getFromClipboard(args); err != nil {
			fmt.Fprintln(os.Stderr, styles.Error("  dump error: "+err.Error()))
		}
	}

	reschedule := func(label string) {
		pendingLabel = label
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(debounce, flush)
	}

	for {
		select {
		case data, ok := <-textChan:
			if ok && len(data.Bytes) > 0 {
				reschedule("📝 Text change detected!\n")
			}
		case data, ok := <-imgChan:
			if ok && len(data.Bytes) > 0 {
				reschedule("🖼️  Image change detected!\n")
			}
		case <-sigChan:
			if timer != nil {
				timer.Stop()
			}
			fmt.Println(styles.Info("\nStopped watcher."))
			return nil
		}
	}
}

// getFromClipboard reads the current clipboard value and dispatches to
// the appropriate handler based on content type.
func getFromClipboard(args []string) error {
	data, format, err := readClipboard()
	if err != nil {
		return err
	}

	var outputFile string
	if len(args) > 0 {
		outputFile = args[0]
	}

	if format == clipboard.FmtText {
		return handleText(data, outputFile)
	}
	return handleImage(data, outputFile)
}
