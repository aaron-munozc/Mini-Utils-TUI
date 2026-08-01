package genv

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/Thompson6626/mini-utils/styles"
	"github.com/spf13/cobra"
)

type EnvEntry struct {
	Key      string
	LineNum  int
	RawValue string
}

var SyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Check if .env and .env.example are in sync",
	Long:  "Compares keys between .env and .env.example to ensure all secrets are documented.",
	RunE: func(cmd *cobra.Command, args []string) error {
		var wg sync.WaitGroup
		var envMap, exampleMap map[string]EnvEntry
		var envErr, exErr error

		wg.Add(2)
		go func() {
			defer wg.Done()
			envMap, envErr = parseEnvFile(".env")
		}()
		go func() {
			defer wg.Done()
			exampleMap, exErr = parseEnvFile(".env.example")
		}()
		wg.Wait()

		if envErr != nil || exErr != nil {
			return fmt.Errorf(styles.Error("✗ Error loading files: env=%v, example=%v"), envErr, exErr)
		}

		missingInExample := findDiff(envMap, exampleMap)
		missingInEnv := findDiff(exampleMap, envMap)

		if len(missingInExample) == 0 && len(missingInEnv) == 0 {
			fmt.Println(styles.Success("✨ Environment files are perfectly in sync!"))
			return nil
		}

		printMismatches("Missing in .env.example (Action Required)", missingInExample, envMap)
		printMismatches("Missing in .env (Local only)", missingInEnv, exampleMap)

		return fmt.Errorf("desync detected: %d issues found", len(missingInExample)+len(missingInEnv))
	},
}

func parseEnvFile(path string) (map[string]EnvEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	keys := make(map[string]EnvEntry)
	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Handle 'export KEY=VAL'
		line = strings.TrimPrefix(line, "export ")

		if parts := strings.SplitN(line, "=", 2); len(parts) >= 1 {
			key := strings.TrimSpace(parts[0])
			if key == "" {
				continue
			}
			val := ""
			if len(parts) == 2 {
				val = parts[1]
			}
			keys[key] = EnvEntry{Key: key, LineNum: lineNum, RawValue: val}
		}
	}
	return keys, scanner.Err()
}

func findDiff(source, target map[string]EnvEntry) []string {
	var diff []string
	for k := range source {
		if _, exists := target[k]; !exists {
			diff = append(diff, k)
		}
	}
	return diff
}

func printMismatches(title string, keys []string, source map[string]EnvEntry) {
	if len(keys) == 0 {
		return
	}
	fmt.Printf("\n%s\n", styles.Warn(title))
	for _, k := range keys {
		fmt.Printf("  %s %-20s %s\n",
			styles.Error("→"),
			styles.Key(k),
			fmt.Sprintf("(line %d)", source[k].LineNum))
	}
}

func init() {
	Cmd.AddCommand(SyncCmd)
}
