package cmd

import (
	"context"
	"log"
	"os"

	"github.com/Thompson6626/mini-utils/cmd/benchmark"
	"github.com/Thompson6626/mini-utils/cmd/clipboardDump"
	"github.com/Thompson6626/mini-utils/cmd/coloredHelp"
	"github.com/Thompson6626/mini-utils/cmd/genv"
	"github.com/Thompson6626/mini-utils/cmd/tree"
	"github.com/Thompson6626/mini-utils/cmd/twColors"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"
)

var (
	rootCmd = &cobra.Command{
		Use:   "mu",
		Args:  cobra.NoArgs,
		Short: "Command line interface for mini utilities",
		RunE: func(cmd *cobra.Command, args []string) error {
			debug := os.Getenv("DEBUG")
			if debug != "" {
				f, err := tea.LogToFile(debug, "")
				if err != nil {
					log.Fatal(err)
				}
				defer f.Close()
			}

			if len(args) == 0 {
				return cmd.Help()
			}

			return nil
		},
		DisableFlagsInUseLine: true,
	}
)

func init() {
	rootCmd.AddCommand(tree.Cmd)
	rootCmd.AddCommand(genv.Cmd)
	rootCmd.AddCommand(coloredHelp.Cmd)
	rootCmd.AddCommand(twColors.Cmd)
	rootCmd.AddCommand(clipboarddump.Cmd)
	rootCmd.AddCommand(benchmark.Cmd)
}

func Execute() {
	if err := fang.Execute(context.Background(), rootCmd); err != nil {
		os.Exit(1)
	}
}
