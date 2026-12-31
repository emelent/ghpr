// ghpr is a terminal UI for reviewing GitHub pull requests, built on
// bubbletea and the GitHub CLI.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ghpr/internal/config"
	"ghpr/internal/editor"
	"ghpr/internal/gh"
	"ghpr/internal/keys"
	"ghpr/internal/state"
	"ghpr/internal/ui"
)

// version is injected at build time via -ldflags "-X main.version=v1.2.3".
var version = "dev"

func usage() {
	fmt.Fprintf(os.Stderr, `ghpr – review GitHub pull requests in the terminal

Usage:
  ghpr [flags] [<number> | <url> | owner/repo#<number>]

Without a PR reference an interactive picker lists open pull requests.
Viewed-file marks and notes are stored in $GHPR_STATE_DIR or the user config
dir (ghpr/viewed.json). Settings (theme, colours, layout, key bindings) are read
from config.toml in the same directory; run "ghpr --init-config" to create it.
Flags win over environment variables, which win over the file.

Flags:
  -R, --repo owner/name   repository (default: repository of the current directory)
  -t, --theme name        UI theme: %s (default: %s, env GHPR_THEME)
  --syntax name           chroma style for syntax highlighting (default: the theme's own, env GHPR_SYNTAX)
  -s, --split             start in side-by-side mode
  -S, --state name        PR picker filter: open (default), closed, merged, all
  --claude path           Claude Code CLI used by p (ask Claude) (default: claude, env GHPR_CLAUDE)
  --claude-model name     model for p, e.g. sonnet or opus (default: the CLI's own, env GHPR_CLAUDE_MODEL)
  --config path           settings file (default: config.toml in the directory above, env GHPR_CONFIG)
  --init-config           write a commented settings file with every default, unless one exists
  --print-config          print that file instead and exit
  --debug-keys            show the name of every key press in the status bar
  --print-keys            print the default key bindings as TOML and exit
  -V, --version           print the version and exit
  -h, --help              show this help

Keys inside the app: press ? for the full list.
`, strings.Join(ui.ThemeNames(), ", "), ui.DefaultTheme)
}

func main() {
	var configPath, repo, theme, syntax, listState, claudeBin, claudeModel string
	var split, help, showVersion, debugKeys, printKeys, printConfig, initConfig bool
	flag.StringVar(&repo, "R", "", "")
	flag.StringVar(&repo, "repo", "", "")
	flag.StringVar(&configPath, "config", os.Getenv("GHPR_CONFIG"), "")
	flag.BoolVar(&printConfig, "print-config", false, "")
	flag.BoolVar(&initConfig, "init-config", false, "")
	flag.StringVar(&theme, "t", os.Getenv("GHPR_THEME"), "")
	flag.StringVar(&theme, "theme", os.Getenv("GHPR_THEME"), "")
	flag.StringVar(&syntax, "syntax", os.Getenv("GHPR_SYNTAX"), "")
	flag.StringVar(&claudeBin, "claude", os.Getenv("GHPR_CLAUDE"), "")
	flag.StringVar(&claudeModel, "claude-model", os.Getenv("GHPR_CLAUDE_MODEL"), "")
	flag.StringVar(&listState, "S", "", "")
	flag.StringVar(&listState, "state", "", "")
	flag.BoolVar(&split, "s", false, "")
	flag.BoolVar(&split, "split", false, "")
	flag.BoolVar(&debugKeys, "debug-keys", false, "")
	flag.BoolVar(&printKeys, "print-keys", false, "")
	flag.BoolVar(&showVersion, "V", false, "")
	flag.BoolVar(&showVersion, "version", false, "")
	flag.BoolVar(&help, "h", false, "")
	flag.BoolVar(&help, "help", false, "")
	flag.Usage = usage
	flag.Parse()
	if printKeys {
		fmt.Print(keys.DefaultTOML())
		if dir, err := state.Dir(); err == nil {
			fmt.Fprintf(os.Stderr, "# save as %s\n", filepath.Join(dir, "keys.toml"))
		}
		return
	}
	if help {
		usage()
		return
	}
	if showVersion {
		fmt.Println("ghpr " + version)
		return
	}

	if printConfig {
		fmt.Print(config.Template())
		return
	}
	stateDir, dirErr := state.Dir()
	explicitConfig := configPath != ""
	if !explicitConfig && dirErr == nil {
		configPath = filepath.Join(stateDir, config.File)
	}
	if initConfig {
		if configPath == "" {
			fail(dirErr)
		}
		if err := config.Init(configPath); err != nil {
			fail(err)
		}
		fmt.Println("wrote " + configPath)
		return
	}
	cfg, haveConfig := config.Default(), false
	if configPath != "" {
		var err error
		if cfg, haveConfig, err = config.Load(configPath); err != nil {
			fail(err)
		}
		if explicitConfig && !haveConfig {
			fail(fmt.Errorf("%s: no such file", configPath))
		}
	}
	// What a flag or environment variable left empty comes from the file.
	theme = orElse(theme, cfg.Theme)
	syntax = orElse(syntax, cfg.Syntax)
	listState = orElse(listState, cfg.ListState)
	claudeBin = orElse(claudeBin, cfg.Claude.Bin)
	claudeModel = orElse(claudeModel, cfg.Claude.Model)
	opts := cfg.Options()
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "s" || f.Name == "split" {
			opts.Split = split
		}
	})
	editor.TmuxWindow = cfg.Editor.TmuxWindow

	if err := ui.ApplyThemeColors(theme, cfg.Colors); err != nil {
		fail(err)
	}
	if syntax == "" {
		t, _ := ui.LookupTheme(orElse(theme, ui.DefaultTheme))
		syntax = t.Syntax
	}

	number := 0
	if flag.NArg() > 0 {
		r, n, err := gh.ParsePRRef(flag.Arg(0))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		number = n
		if r != "" && repo == "" {
			repo = r
		}
	}
	if repo == "" {
		r, err := gh.CurrentRepo()
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot determine repository; pass -R owner/name or a PR URL")
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		repo = r
	}

	model := ui.New(&gh.Client{Repo: repo}, number, syntax)
	model.SetOptions(opts)
	model.SetListState(listState)
	model.SetDebugKeys(debugKeys)
	model.SetClaude(claudeBin, claudeModel)
	km, keysPath := keys.Default(), ""
	if dirErr == nil {
		if st, err := state.Open(stateDir); err == nil {
			model.SetStore(st)
		} else {
			fmt.Fprintln(os.Stderr, "warning: viewed-file state disabled:", err)
		}
		// keys.toml predates config.toml and still works; [keys] in
		// config.toml is applied on top of it.
		path := filepath.Join(stateDir, "keys.toml")
		var err error
		if km, err = keys.Load(path); err != nil {
			fail(err)
		}
		if _, statErr := os.Stat(path); statErr == nil {
			keysPath = path
		}
	}
	if err := km.ApplyTables(cfg.Keys); err != nil {
		fail(fmt.Errorf("%s: keys: %w", configPath, err))
	}
	if len(cfg.Keys) > 0 || (haveConfig && keysPath == "") {
		keysPath = configPath
	}
	model.SetKeys(km, keysPath) // no path: the help screen says "built-in defaults"
	p := tea.NewProgram(model)
	final, err := p.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if fm, ok := final.(*ui.Model); ok && fm.Fatal() != nil {
		fmt.Fprintln(os.Stderr, fm.Fatal())
		os.Exit(1)
	}
}

// fail reports a problem with the arguments or settings and exits.
func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

// orElse returns s, or def when s is empty.
func orElse(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
