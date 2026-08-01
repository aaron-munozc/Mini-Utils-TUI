package coloredHelp

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

// helpFlag is the flag appended to obtain help output (default: --help).
var helpFlag string

// Cmd is the root command. When invoked as "ch <cmd> [args...]" it runs the
// target command with its help flag and applies the colour theme.
var Cmd = &cobra.Command{
	Use:                   "ch [command] [args...]",
	Aliases:               []string{"clrh"},
	Short:                 "Apply a colour theme to CLI help output",
	Example:               "ch git remote\nch uv add\nch --help-flag=help mycli",
	Args:                  cobra.ArbitraryArgs,
	DisableFlagsInUseLine: true,
	// SilenceErrors lets us print a clean message instead of cobra's default.
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if debugPath := os.Getenv("DEBUG"); debugPath != "" {
			f, err := tea.LogToFile(debugPath, "")
			if err != nil {
				log.Fatal(err)
			}
			defer f.Close()
		}

		// Ensure styles are loaded once before any colorize call.
		if err := Init(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not load styles: %v\n", err)
		}

		// Default to colouring our own help when called without arguments.
		if len(args) == 0 {
			args = []string{"ch"}
		}

		output, exitCode, err := getHelpOutput(args, helpFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "⚠  Failed to run command: %v\n", err)
			if output != "" {
				// Still colourize whatever partial output we received.
				fmt.Fprint(os.Stderr, colorize(output))
			}
			os.Exit(exitCode)
		}

		// Write to stdout; preserve any trailing newline exactly as received.
		fmt.Print(colorize(output))
		return nil
	},
}

// getHelpOutput runs the target command and returns its combined help text,
// the process exit code, and any execution error.
//
// The help flag is injected at the position that produces the most useful
// output for the majority of CLIs:
//   - If the user already supplied a help flag anywhere in args, we don't add one.
//   - Otherwise we append the flag at the end, after all subcommands/arguments,
//     because most CLIs (cobra, click, argparse, clap…) accept "--help" at any
//     position, and appending avoids interfering with subcommand routing.
//
// Many tools print their help to stderr with a non-zero exit code (e.g. when
// invoked without required arguments). We therefore collect both stdout and
// stderr and treat a non-zero exit as a soft failure — we still colourize
// whatever text was produced.
func getHelpOutput(args []string, flag string) (output string, exitCode int, err error) {
	cmdName := args[0]
	cmdArgs := make([]string, len(args)-1)
	copy(cmdArgs, args[1:])

	if !containsHelpFlag(cmdArgs) {
		cmdArgs = append(cmdArgs, flag)
	}

	var stdout, stderr bytes.Buffer
	c := exec.Command(cmdName, cmdArgs...)
	c.Stdout = &stdout
	c.Stderr = &stderr

	runErr := c.Run()

	// Combine stdout + stderr; help text can live in either.
	combined := stdout.String()
	if se := stderr.String(); se != "" {
		if combined != "" {
			combined += se
		} else {
			combined = se
		}
	}

	if runErr != nil {
		code := 1
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitCode()
		}
		return combined, code, runErr
	}

	return combined, 0, nil
}

// containsHelpFlag reports whether any element of args looks like a help flag.
func containsHelpFlag(args []string) bool {
	for _, a := range args {
		switch strings.ToLower(a) {
		case "-h", "--help", "help":
			return true
		}
	}
	return false
}

func init() {
	Cmd.AddCommand(DesignCmd)

	Cmd.PersistentFlags().StringVarP(
		&helpFlag,
		"help-flag", "f",
		"--help",
		`Help flag to append to the target command (e.g. --help, -h, help)`,
	)
}
