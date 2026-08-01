package benchmark

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

// ---------- Constants ----------

const (
	benchEnv       = "MU_BENCH_RECURSION_DEPTH"
	minTableWidth  = 40 // below this width we degrade gracefully
	defaultTimeout = 30 * time.Second
)

// ---------- Flags ----------

var (
	showOutput   bool
	runAmount    int
	maxRecursion int
	timeoutSecs  int
)

// ---------- Styles ----------

var (
	subtleColor  = lipgloss.AdaptiveColor{Light: "#D9D9D9", Dark: "#383838"}
	accentColor  = lipgloss.Color("#874BFD")
	successColor = lipgloss.Color("#A8CC8C")
	warningColor = lipgloss.Color("#DBAB79")
	errorColor   = lipgloss.Color("#E88388")
	timeoutColor = lipgloss.Color("#DBAB79")
	dimColor     = lipgloss.Color("#626262")
	labelColor   = lipgloss.Color("#94A3B8")

	baseStyle = lipgloss.NewStyle().Padding(1, 2)

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor).
			MarginBottom(1)

	labelStyle = lipgloss.NewStyle().
			Foreground(labelColor).
			MarginBottom(1)

	valueStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#F8FAFC"))

	footerStyle = lipgloss.NewStyle().
			MarginTop(1).
			Foreground(lipgloss.AdaptiveColor{Light: "#888", Dark: "#555"})

	keyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFF")).
			Background(lipgloss.Color("#3C3C5A")).
			Padding(0, 1)
)

// ---------- Cobra command ----------

var Cmd = &cobra.Command{
	Use:   "bench [command] [args...]",
	Short: "Benchmark a command with live telemetry",
	Long: `bench runs a command repeatedly, measures wall-clock duration for each run,
and displays live statistics (average, std deviation, min/max) with a progress bar.

Recursion guard: when the benchmarked command is itself "mu bench", the
MU_BENCH_RECURSION_DEPTH environment variable is used to detect and limit
nesting depth. Use --max-recursion to control how deep nesting is allowed.`,
	Example: "  mu bench sleep 1\n  mu bench --runs 20 --timeout 60 go test ./...",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Read the recursion depth injected by a parent bench invocation.
		curDepth := 0
		if v := os.Getenv(benchEnv); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				curDepth = n
			}
		}

		// Recursion guard: block if we're already nested beyond the limit.
		// maxRecursion < 0 means unlimited; 0 means no recursion at all.
		if maxRecursion >= 0 && curDepth >= maxRecursion {
			return fmt.Errorf(
				"recursion limit reached (depth %d, limit %d); "+
					"use --max-recursion to raise the limit",
				curDepth, maxRecursion,
			)
		}

		timeout := time.Duration(timeoutSecs) * time.Second

		m := initialModel(args, curDepth, timeout)
		p := tea.NewProgram(m, tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("TUI failed: %w", err)
		}
		return nil
	},
}

func init() {
	f := Cmd.Flags()
	f.BoolVar(&showOutput, "show-output", false, "Stream stdout/stderr of each run below the table")
	f.IntVarP(&runAmount, "runs", "r", 10, "Number of timed runs")
	f.IntVarP(&maxRecursion, "max-recursion", "m", -1, "Max nesting depth (-1 = unlimited, 0 = disallow)")
	f.IntVarP(&timeoutSecs, "timeout", "t", 30, "Per-run timeout in seconds (0 = no timeout)")
}

// ---------- Messages ----------

// runStatus distinguishes why a run ended.
type runStatus int

const (
	statusOK      runStatus = iota
	statusError             // non-zero exit
	statusTimeout           // context deadline exceeded
)

func (s runStatus) String() string {
	switch s {
	case statusOK:
		return "✓ OK"
	case statusTimeout:
		return "⏱ TIMEOUT"
	default:
		return "✗ ERR"
	}
}

func (s runStatus) color() lipgloss.Color {
	switch s {
	case statusOK:
		return successColor
	case statusTimeout:
		return timeoutColor
	default:
		return errorColor
	}
}

type runFinishedMsg struct {
	index  int // which run just finished (1-based, captured at dispatch)
	dur    time.Duration
	status runStatus
	output string // combined stdout+stderr if showOutput is true
}

// ---------- Data ----------

type runResult struct {
	index  int
	dur    time.Duration
	status runStatus
	output string
}

// stats holds the live aggregate values recomputed after each run.
type stats struct {
	avg    time.Duration
	stdDev time.Duration
	min    time.Duration
	max    time.Duration
	// Running totals for incremental computation.
	sumNs int64
	count int
}

// update incorporates one new duration into the running stats.
// Full O(n) variance is still needed because we store durations, not
// the Welford variables — but we avoid recomputing sum/min/max from scratch.
func (s *stats) update(results []runResult) {
	n := len(results)
	if n == 0 {
		return
	}

	// Recompute from the full slice. This is called once per completed run
	// so total work is O(runs²/2) ≈ O(100) for the default of 10 runs — fine.
	// Correctness is preferred over micro-optimisation here.
	var sumNs int64
	mn := results[0].dur
	mx := results[0].dur

	for _, r := range results {
		ns := r.dur.Nanoseconds()
		sumNs += ns
		if r.dur < mn {
			mn = r.dur
		}
		if r.dur > mx {
			mx = r.dur
		}
	}

	avgNs := sumNs / int64(n)

	// Sample variance (Bessel's correction: divide by n-1) gives an unbiased
	// estimate of population variance, which matters for small run counts.
	var varianceSum float64
	for _, r := range results {
		diff := float64(r.dur.Nanoseconds() - avgNs)
		varianceSum += diff * diff
	}
	divisor := float64(n)
	if n > 1 {
		divisor = float64(n - 1) // Bessel's correction
	}

	s.avg = time.Duration(avgNs)
	s.stdDev = time.Duration(math.Sqrt(varianceSum / divisor))
	s.min = mn
	s.max = mx
	s.sumNs = sumNs
	s.count = n
}

// ---------- Model ----------

type model struct {
	command   []string
	results   []runResult
	tableRows []table.Row // maintained incrementally
	stats     stats

	spinner  spinner.Model
	progress progress.Model
	table    table.Model

	width, height int
	timeout       time.Duration

	currentRun int // number of runs dispatched so far
	totalRuns  int
	depth      int // recursion depth of this invocation
	maxDepth   int

	done     bool
	quitting bool
}

func initialModel(args []string, depth int, timeout time.Duration) *model {
	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "#", Width: 5},
			{Title: "Duration", Width: 18},
			{Title: "Status", Width: 12},
		}),
		table.WithFocused(true),
		table.WithHeight(10),
	)

	ts := table.DefaultStyles()
	ts.Header = ts.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		Bold(true).
		Foreground(accentColor)
	ts.Selected = ts.Selected.
		Foreground(lipgloss.Color("#FFF")).
		Background(accentColor).
		Bold(true)
	t.SetStyles(ts)

	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(accentColor)

	prog := progress.New(
		progress.WithDefaultGradient(),
		progress.WithoutPercentage(), // we render our own "n/N" counter
	)

	return &model{
		command:   args,
		totalRuns: runAmount,
		depth:     depth,
		maxDepth:  maxRecursion,
		timeout:   timeout,
		spinner:   sp,
		progress:  prog,
		table:     t,
	}
}

// ---------- Init ----------

func (m *model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		m.dispatchRun(), // kick off run #1
	)
}

// ---------- dispatchRun ----------

// dispatchRun captures the current run index and other read-only fields by
// value *before* returning the tea.Cmd closure. This means the goroutine
// that executes the command never reads m.* fields, eliminating the data race.
func (m *model) dispatchRun() tea.Cmd {
	if m.currentRun >= m.totalRuns {
		return nil
	}

	// Capture everything the goroutine needs right now, on the main loop.
	index := m.currentRun + 1 // 1-based run number
	command := m.command      // slice header is immutable after creation
	depth := m.depth
	timeout := m.timeout
	capture := showOutput // read flag once

	m.currentRun++ // mark as dispatched immediately

	return func() tea.Msg {
		var ctx context.Context
		var cancel context.CancelFunc
		if timeout > 0 {
			ctx, cancel = context.WithTimeout(context.Background(), timeout)
		} else {
			ctx, cancel = context.WithCancel(context.Background())
		}
		defer cancel()

		execCmd := exec.CommandContext(ctx, command[0], command[1:]...)
		execCmd.Env = append(os.Environ(),
			fmt.Sprintf("%s=%d", benchEnv, depth+1),
		)

		var outBuf strings.Builder
		if capture {
			execCmd.Stdout = &outBuf
			execCmd.Stderr = &outBuf
		}

		start := time.Now()
		runErr := execCmd.Run()
		dur := time.Since(start)

		// Distinguish timeout from generic failure.
		status := statusOK
		if runErr != nil {
			if ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				status = statusTimeout
			} else {
				status = statusError
			}
		}

		return runFinishedMsg{
			index:  index,
			dur:    dur,
			status: status,
			output: outBuf.String(),
		}
	}
}

// ---------- Update ----------

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeComponents()
		// Do NOT return early — fall through so other pending messages are handled.

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.quitting = true
			return m, tea.Quit
		}

	case runFinishedMsg:
		result := runResult{
			index:  msg.index,
			dur:    msg.dur,
			status: msg.status,
			output: msg.output,
		}
		m.results = append(m.results, result)
		m.stats.update(m.results)

		// Append one row instead of rebuilding the whole slice.
		m.tableRows = append(m.tableRows, makeRow(result))
		m.table.SetRows(m.tableRows)
		m.table.SetCursor(len(m.results) - 1) // auto-scroll to latest

		// Dispatch the next run, or mark done.
		if next := m.dispatchRun(); next != nil {
			cmds = append(cmds, next)
		} else {
			m.done = true
		}

	case spinner.TickMsg:
		if !m.done {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}

	case progress.FrameMsg:
		newProg, cmd := m.progress.Update(msg)
		m.progress = newProg.(progress.Model)
		cmds = append(cmds, cmd)
	}

	// Always pass messages to the table so keyboard scrolling works.
	var tCmd tea.Cmd
	m.table, tCmd = m.table.Update(msg)
	cmds = append(cmds, tCmd)

	return m, tea.Batch(cmds...)
}

// resizeComponents updates all width-sensitive components when the terminal
// is resized. Called from the WindowSizeMsg handler.
func (m *model) resizeComponents() {
	inner := m.width - baseStyle.GetHorizontalPadding()
	if inner < minTableWidth {
		inner = minTableWidth
	}

	m.progress.Width = inner

	// Distribute table width: # = 5, Status = 12, rest goes to Duration.
	durWidth := inner - 5 - 12 - 6 // 6 = borders + spacing
	if durWidth < 10 {
		durWidth = 10
	}
	m.table.SetColumns([]table.Column{
		{Title: "#", Width: 5},
		{Title: "Duration", Width: durWidth},
		{Title: "Status", Width: 12},
	})
}

// ---------- makeRow ----------

// makeRow builds a styled table.Row for one result. Called once per result,
// not on every View() call, so the lipgloss style is only constructed once.
func makeRow(r runResult) table.Row {
	statusStr := lipgloss.NewStyle().
		Foreground(r.status.color()).
		Bold(r.status == statusOK).
		Render(r.status.String())

	return table.Row{
		strconv.Itoa(r.index),
		formatDuration(r.dur),
		statusStr,
	}
}

// ---------- View ----------

func (m *model) View() string {
	if m.quitting {
		return lipgloss.NewStyle().
			Foreground(subtleColor).
			Render("\n  Benchmark aborted.\n")
	}

	// ── 1. Header ───────────────────────────────────────────────────────
	spinView := m.spinner.View()
	if m.done {
		spinView = lipgloss.NewStyle().Foreground(successColor).Render("✓")
	}
	cmdStr := lipgloss.NewStyle().Foreground(lipgloss.Color("#CBD5E1")).
		Render(strings.Join(m.command, " "))
	header := titleStyle.Render(fmt.Sprintf("%s  Benchmarking: %s", spinView, cmdStr))

	// ── 2. Stats cards ──────────────────────────────────────────────────
	stats := m.renderStats()

	// ── 3. Progress bar ─────────────────────────────────────────────────
	pct := 0.0
	if m.totalRuns > 0 {
		pct = float64(m.currentRun) / float64(m.totalRuns)
	}
	counter := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#94A3B8")).
		Render(fmt.Sprintf("  %d / %d", m.currentRun, m.totalRuns))
	prog := lipgloss.NewStyle().MarginTop(1).MarginBottom(1).
		Render(m.progress.ViewAs(pct) + counter)

	// ── 4. Results table ────────────────────────────────────────────────
	tableBox := lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(subtleColor).
		Render(m.table.View())

	// ── 5. Captured output (optional) ───────────────────────────────────
	var outputSection string
	if showOutput && len(m.results) > 0 {
		last := m.results[len(m.results)-1]
		if last.output != "" {
			outputSection = lipgloss.JoinVertical(lipgloss.Left,
				lipgloss.NewStyle().MarginTop(1).Foreground(labelColor).Render("── output (last run) ──"),
				lipgloss.NewStyle().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(subtleColor).
					Padding(0, 1).
					Render(last.output),
			)
		}
	}

	// ── 6. Footer ───────────────────────────────────────────────────────
	footer := m.renderFooter()

	parts := []string{header, stats, prog, tableBox}
	if outputSection != "" {
		parts = append(parts, outputSection)
	}
	parts = append(parts, footer)

	body := lipgloss.JoinVertical(lipgloss.Left, parts...)
	return baseStyle.Render(body)
}

// renderStats builds the three stat cards, adapting their width to the
// available terminal space instead of using a fixed 22-column width.
func (m *model) renderStats() string {
	inner := m.width - baseStyle.GetHorizontalPadding()
	// Three cards with a 2-column gap each; minimum 14 wide.
	cardW := (inner - 6) / 3
	if cardW < 14 {
		cardW = 14
	}

	cs := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(subtleColor).
		Padding(0, 2).
		MarginRight(2).
		Width(cardW)

	// Average — colour shifts to warning when slow.
	avgColor := successColor
	if m.stats.avg > 500*time.Millisecond {
		avgColor = warningColor
	}
	avgVal := "—"
	if m.stats.count > 0 {
		avgVal = formatDuration(m.stats.avg)
	}
	avgCard := cs.Render(labelStyle.Render("Average") + "\n" +
		valueStyle.Foreground(avgColor).Render(avgVal))

	// Std deviation — populated once we have at least 2 results.
	devVal := "—"
	if m.stats.count > 1 {
		devVal = formatDuration(m.stats.stdDev)
	}
	devCard := cs.Render(labelStyle.Render("Std Dev (σ)") + "\n" +
		valueStyle.Render(devVal))

	// Min / Max
	minMaxVal := "— / —"
	if m.stats.count > 0 {
		minMaxVal = formatDuration(m.stats.min) + " / " + formatDuration(m.stats.max)
	}
	minMaxCard := cs.Render(labelStyle.Render("Min / Max") + "\n" +
		valueStyle.Render(minMaxVal))

	return lipgloss.JoinHorizontal(lipgloss.Top, avgCard, devCard, minMaxCard)
}

// renderFooter builds the keybind hint bar.
func (m *model) renderFooter() string {
	kh := func(key, label string) string {
		return keyStyle.Render(key) + " " +
			lipgloss.NewStyle().Foreground(dimColor).Render(label)
	}
	sep := lipgloss.NewStyle().Foreground(dimColor).Render("  │  ")

	var hints []string
	if !m.done {
		hints = append(hints, kh("q / ctrl+c", "abort"))
	} else {
		hints = append(hints, kh("q", "quit"))
	}
	hints = append(hints,
		kh("↑ / ↓", "scroll"),
	)

	return footerStyle.Render(strings.Join(hints, sep))
}

// ---------- Helpers ----------

// formatDuration produces a compact, human-readable duration string.
// time.Duration.String() outputs things like "1m2.003456789s" which is verbose.
// We round to a sensible precision based on magnitude.
func formatDuration(d time.Duration) string {
	switch {
	case d < time.Microsecond:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	case d < time.Millisecond:
		return fmt.Sprintf("%.2fµs", float64(d.Nanoseconds())/1e3)
	case d < time.Second:
		return fmt.Sprintf("%.2fms", float64(d.Nanoseconds())/1e6)
	case d < time.Minute:
		return fmt.Sprintf("%.3fs", d.Seconds())
	default:
		return fmt.Sprintf("%dm%.3fs", int(d.Minutes()), math.Mod(d.Seconds(), 60))
	}
}
