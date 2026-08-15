package tree

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Thompson6626/mini-utils/styles"
	"github.com/atotto/clipboard"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
	"github.com/spf13/cobra"
)

var (
	maxLevel          int
	maxFilesPerFolder int
	ignoreGitIgnore   bool
	copyToClipboard   bool
	sortMode          = ModeName
)

var Cmd = &cobra.Command{
	Use:   "tree [dir]",
	Args:  cobra.MaximumNArgs(1),
	Short: "Print the file structure of the current folder",
	RunE: func(cmd *cobra.Command, args []string) error {
		var dir string
		var err error

		switch len(args) {
		case 0:
			dir, err = os.Getwd()
			if err != nil {
				fmt.Println(styles.Error(err.Error()))
				return err
			}
		case 1:
			dir = args[0]
		default:
			return fmt.Errorf("expected at most one argument, got %d", len(args))
		}

		// Create manager (contains renderers, excludes, branch chars)
		mgr, err := NewManager()
		if err != nil {
			return err
		}

		// Load default + custom theme (if present)
		if err := mgr.Load(); err != nil {
			return err
		}

		// Prepare output writer (optionally buffer for clipboard)
		var buf bytes.Buffer
		var out io.Writer
		if copyToClipboard {
			out = io.MultiWriter(os.Stdout, &buf)
		} else {
			out = os.Stdout
		}

		// Build gitignore matcher once (rooted at dir)
		var matcher gitignore.Matcher
		if !ignoreGitIgnore {
			fs := osfs.New(dir)
			patterns, err := gitignore.ReadPatterns(fs, nil)
			if err != nil {
				return err
			}
			if len(patterns) > 0 {
				tmp := gitignore.NewMatcher(patterns) // value
				matcher = tmp                         // pointer to value
			}
		}

		// Print tree using the manager. root and start path are 'dir'
		if err := printTree(mgr, dir, dir, "", 0, matcher, out); err != nil {
			return err
		}

		// Copy to clipboard if requested
		if copyToClipboard {
			if err := clipboard.WriteAll(buf.String()); err != nil {
				fmt.Fprintln(os.Stderr, styles.Error("failed to copy to clipboard: "+err.Error()))
				return err
			}
			fmt.Fprintln(os.Stdout, styles.Info("copied output to clipboard"))
		}

		return nil
	},
}

// shouldExclude checks manager's exclude rules for a file/folder entry.
func shouldExclude(m *Manager, entry os.DirEntry) bool {
	excluders := m.FileExcludes
	if entry.IsDir() {
		excluders = m.FolderExcludes
	}

	for _, e := range excluders {
		switch e.Rule.Type {
		case "glob":
			if matched, err := filepath.Match(e.Rule.Pattern, entry.Name()); err == nil && matched {
				return true
			}
		case "regex":
			if e.Regex != nil && e.Regex.MatchString(entry.Name()) {
				return true
			}
		}
	}
	return false
}

// connectorParts returns the connector text and the prefix to be used for child entries.
func connectorParts(m *Manager, i, total int, prefix string) (connector, newPrefix string) {
	horiz := m.TreeRenderers[ConnectorHorizontal].RenderFunc()

	if i == total-1 {
		// last child
		return m.TreeRenderers[EndNode].RenderFunc() + horiz + horiz + " ", prefix + "    "
	}
	// not last
	return m.TreeRenderers[SplitNode].RenderFunc() + horiz + horiz + " ",
		prefix + m.TreeRenderers[ConnectorVertical].RenderFunc() + "   "
}

// isGitIgnored checks the matcher for a path (path can be a file or dir path).
// rootDir must be the same directory used to build the matcher.
func isGitIgnored(m gitignore.Matcher, rootDir, path string, isDir bool) bool {
	if m == nil {
		return false
	}
	rel, err := filepath.Rel(rootDir, path)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return false
	}
	segs := strings.Split(rel, "/")
	return m.Match(segs, isDir) // valid because pointer -> value receiver method
}

// printTree walks directory `path` and prints entries using manager renderers.
// matcher is built for `rootDir` and should be reused across calls.
func printTree(m *Manager, rootDir, path, prefix string, level int, matcher gitignore.Matcher, out io.Writer) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}

	// Filter entries first so that connector calculation is correct
	var visible []os.DirEntry
	for _, entry := range entries {
		// Respect user-config excludes (from Manager)
		if shouldExclude(m, entry) {
			continue
		}

		// Respect .gitignore rules (if enabled)
		if !ignoreGitIgnore && matcher != nil {
			entryPath := filepath.Join(path, entry.Name())
			if isGitIgnored(matcher, rootDir, entryPath, entry.IsDir()) {
				// If a directory is ignored we will neither print it nor recurse into it.
				continue
			}
		}

		visible = append(visible, entry)
	}

	sort.Slice(visible, func(i, j int) bool {
		a, b := visible[i], visible[j]

		switch sortMode {
		case ModeExtension:
			extA := strings.ToLower(filepath.Ext(a.Name()))
			extB := strings.ToLower(filepath.Ext(b.Name()))
			if extA == extB {
				return strings.ToLower(a.Name()) < strings.ToLower(b.Name())
			}
			return extA < extB

		case ModeSize, ModeModified:
			infoA, errA := a.Info()
			infoB, errB := b.Info()

			// Fallback to name if we can't get file info
			if errA != nil || errB != nil {
				return strings.ToLower(a.Name()) < strings.ToLower(b.Name())
			}

			if sortMode == ModeSize {
				if infoA.Size() == infoB.Size() {
					return strings.ToLower(a.Name()) < strings.ToLower(b.Name())
				}
				return infoA.Size() < infoB.Size()
			}

			// ModeModified
			if infoA.ModTime().Equal(infoB.ModTime()) {
				return strings.ToLower(a.Name()) < strings.ToLower(b.Name())
			}
			return infoA.ModTime().Before(infoB.ModTime())

		case ModeName:
			fallthrough
		default:
			return strings.ToLower(a.Name()) < strings.ToLower(b.Name())
		}
	})

	var hiddenCount int
	totalNodes := len(visible)

	if maxFilesPerFolder != -1 && len(visible) > maxFilesPerFolder {
		hiddenCount = len(visible) - maxFilesPerFolder
		totalNodes = maxFilesPerFolder + 1 // +1 for the "..." indicator node
		visible = visible[:maxFilesPerFolder]
	}

	for i, entry := range visible {
		connector, newPrefix := connectorParts(m, i, totalNodes, prefix)

		name, err := Render(m, entry)
		if err != nil {
			return err
		}

		fmt.Fprintln(out, prefix+connector+name)

		if entry.IsDir() {
			if maxLevel != -1 && level >= maxLevel {
				continue
			}

			subPath := filepath.Join(path, entry.Name())
			if err := printTree(m, rootDir, subPath, newPrefix, level+1, matcher, out); err != nil {
				return err
			}
		}
	}

	if hiddenCount > 0 {
		connector, _ := connectorParts(m, totalNodes-1, totalNodes, prefix)
		fmt.Fprintf(out, "%s%s[... %d items omitted]\n", prefix, connector, hiddenCount)
	}

	return nil
}

// Render finds the first matching style renderer for the file/folder and applies it.
func Render(m *Manager, file os.DirEntry) (string, error) {
	renderers := m.FileRenderers
	if file.IsDir() {
		renderers = m.FolderRenderers
	}

	name := file.Name()

	for _, r := range renderers {
		switch r.Config.Type {
		case "glob":
			matched, err := filepath.Match(r.Config.Pattern, name)
			if err != nil {
				// invalid pattern — skip
				continue
			}
			if matched {
				return r.RenderFunc(name), nil
			}
		case "regex":
			if r.Regex != nil && r.Regex.MatchString(name) {
				return r.RenderFunc(name), nil
			}
		}
	}

	// no renderer matched — return raw name
	return name, nil
}

func init() {
	Cmd.AddCommand(ConfigCmd)

	Cmd.Flags().IntVarP(&maxLevel, "max-depth", "L", -1, "Maximum display depth of the directory tree (-1 for no limit)")

	Cmd.Flags().BoolVarP(&ignoreGitIgnore, "no-ignore", "I", false, "Do not respect .gitignore rules")

	Cmd.Flags().BoolVarP(&copyToClipboard, "clipboard", "c", false, "Copy the output to the system clipboard")

	Cmd.Flags().IntVarP(&maxFilesPerFolder, "max-entries", "m", -1, "Skip directories containing more than this number of entries (-1 for no limit)")

	// --- BIND THE ENUM FLAG HERE ---
	Cmd.Flags().VarP(&sortMode, "sort", "s", "Sort entries by [name|extension|size|modified]")
}
