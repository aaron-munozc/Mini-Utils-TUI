# mini-utils (`mu`)

A small, composable command-line utility collection written in Go. `mu` provides mini-utilities for everyday developer workflows, including file-tree printing, environment file generation, Tailwind color exploration, CLI help theming, and clipboard dumping.

**Go version:** `1.24.5`

---

## Features

| Command     | Description                                                                 |
|-------------|-----------------------------------------------------------------------------|
| `ch`        | Apply a color theme to CLI help output.                                     |
| `genv`      | Generate or update a `.env.example` from an existing `.env` file.           |
| `tree`      | Print the file structure of the current folder (simple `tree`-like output). |
| `twcolors`  | Explore and copy Tailwind CSS colors from the terminal.                     |
| `cbdump`    | Dump clipboard contents to a file or stdout.                                |
 | `benchmark` | Benchmark a given cli command and get results in a bubble tea table.        |

Use `mu` or `mu [command] --help` to see command-specific usage.

---

## Requirements

* Go `1.24.5` (module requires this Go version).
* Supported OS: Linux, macOS, Windows. Clipboard support depends on platform and available system clipboard utilities.

---

## Installation

### Install latest release

```bash
go install github.com/Thompson6626/mini-utils@latest
```

Ensure `$GOPATH/bin` or `$(go env GOBIN)` is in your `PATH`.

### Build from source

```bash
git clone https://github.com/Thompson6626/mini-utils.git
cd mini-utils
go build -o mu .
# Optional: target specific platform
# GOOS=windows GOARCH=amd64 go build -o mu.exe ./cmd
```

---

## Usage Examples

Show top-level help:

```bash
mu
# or
mu --help
```

Run a specific command:

```bash
mu tree        # prints file tree for current folder
mu twcolors    # launches Tailwind color explorer / copier
mu genv        # generates .env.example from .env
mu ch          # apply / preview CLI color theme
mu cbdump      # dump clipboard contents to a file or stdout
mu benchmark   # benchmarks the given command
```

For command-specific flags and options:

```bash
mu [command] --help
```
---

## Examples / Screenshots

### 1. `ch` command — Before & After

**Before (`uv --help`)**

![Before applying mu ch](screenshots/BeforeCh.png)

**After (`mu ch uv`)**

![After applying mu ch](screenshots/AfterCh.png)

---

### 2. `twcolors` command

Interactive Tailwind color explorer:

![twcolors demo](screenshots/TwColors.png)

---

### 3. `tree` command

Prints a file structure for the current folder:

![tree command demo](screenshots/Tree.png)



---

## Autocompletion

Generate completion scripts for your shell:

**Bash**

```bash
mu completion bash > ~/.local/share/bash-completion/completions/mu
```

**Zsh**

```bash
mu completion zsh > "${fpath[1]}/_mu"
```

**Fish**

```bash
mu completion fish > ~/.config/fish/completions/mu.fish
```

**PowerShell**

```powershell
mu completion powershell > mu.ps1
```

(Exact install location may vary by OS and user configuration.)

---

## Development

Run locally without building:

```bash
go run main.go
# or run a specific subcommand
go run main.go tree
```

**Project layout:**

```
cmd/            # subcommands
go.mod
go.sum
main.go         # entry file
README.md
styles/         # CLI styling helpers
```

---

## Key Dependencies

* `github.com/spf13/cobra` — CLI command parsing and structure
* `github.com/charmbracelet/bubbletea` & `github.com/charmbracelet/bubbles` — TUI framework for interactive commands
* `github.com/charmbracelet/lipgloss` — terminal styling and theming
* `github.com/lucasb-eyer/go-colorful` — color conversions and manipulations
* `github.com/muesli/gamut` — color palettes and utilities
* `golang.design/x/clipboard` — cross-platform clipboard access
* `github.com/charmbracelet/fang` — easy coloring of Cobra help output

---

## Notes

* Clipboard behavior for `twcolors` and `cbdump` depends on `golang.design/x/clipboard` support. Some environments (e.g., WSL without host clipboard access, remote terminals) may not provide clipboard functionality.
