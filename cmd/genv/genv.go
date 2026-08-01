package genv

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Thompson6626/mini-utils/styles"
	"github.com/spf13/cobra"
)

var (
	inputPath    string
	outputPath   string
	omitComments bool
	overwrite    bool
	dryRun       bool
)

var Cmd = &cobra.Command{
	Use:     "genv",
	Short:   "Generate a clean .env.example from your .env",
	Long:    "Parses your .env file and creates a template. It automatically strips values to keep your secrets safe.",
	Example: "  genv -i .env.prod -o .env.template\n  genv --omit-comments --overwrite",
	RunE:    runGenerate,
}

func init() {
	Cmd.SilenceUsage = true
	Cmd.SilenceErrors = true

	f := Cmd.Flags()
	f.StringVarP(&inputPath, "input", "i", ".env", "Source .env file")
	f.StringVarP(&outputPath, "output", "o", ".env.example", "Destination file")
	f.BoolVarP(&omitComments, "omit-comments", "c", false, "Do not copy comments to output")
	f.BoolVarP(&overwrite, "overwrite", "w", false, "Force overwrite if output exists")
	f.BoolVar(&dryRun, "dry-run", false, "Preview changes without writing to disk")
}

func runGenerate(_ *cobra.Command, _ []string) error {
	file, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf(styles.Error("✗ Cannot open source: %v"), err)
	}
	defer file.Close()

	var output strings.Builder
	var keysProcessed int
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Handle comments/whitespace
		if line == "" || strings.HasPrefix(line, "#") {
			if !omitComments {
				output.WriteString(line + "\n")
			}
			continue
		}

		// Parse Key/Value
		// We use SplitN to ensure we only split at the first '='
		cleanLine := strings.TrimPrefix(line, "export ")
		parts := strings.SplitN(cleanLine, "=", 2)

		if len(parts) >= 1 {
			key := strings.TrimSpace(parts[0])
			// Logic: Always output KEY=
			// We never include the actual value for security
			output.WriteString(fmt.Sprintf("%s=\n", key))
			keysProcessed++
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf(styles.Error("✗ Reading error: %v"), err)
	}

	if dryRun {
		fmt.Println(styles.Warn("--- DRY RUN PREVIEW ---"))
		fmt.Println(output.String())
		fmt.Println(styles.Warn("--- END PREVIEW ---"))
		return nil
	}

	// Safety Check
	if !overwrite {
		if _, err := os.Stat(outputPath); err == nil {
			return fmt.Errorf(styles.Warn("⚠ File '%s' exists. Use -w to overwrite."), outputPath)
		}
	}

	if err := os.WriteFile(outputPath, []byte(output.String()), 0644); err != nil {
		return fmt.Errorf(styles.Error("✗ Write failed: %v"), err)
	}

	fmt.Printf("%s Generated %s with %s\n",
		styles.Success("✅"),
		styles.Key(outputPath),
		styles.Success(fmt.Sprintf("%d keys", keysProcessed)))

	return nil
}
