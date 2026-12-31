// Package config loads ghpr's settings file, config.toml: theme and colours,
// layout, tools and key bindings.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"ghpr/internal/keys"
	"ghpr/internal/ui"
)

// File is the name of the settings file in the state directory.
const File = "config.toml"

// Config is everything config.toml can set.
type Config struct {
	Theme     string `toml:"theme"`
	Syntax    string `toml:"syntax"`
	ListState string `toml:"list_state"`

	UI     UI     `toml:"ui"`
	Claude Claude `toml:"claude"`
	Editor Editor `toml:"editor"`

	Colors map[string]string         `toml:"colors"`
	Keys   map[string]map[string]any `toml:"keys"`
}

// UI is the [ui] table.
type UI struct {
	Split         bool `toml:"split"`
	ShowFiles     bool `toml:"show_files"`
	Tree          bool `toml:"tree"`
	FilesWidth    int  `toml:"files_width"`
	TabWidth      int  `toml:"tab_width"`
	StatusSeconds int  `toml:"status_seconds"`
}

// Claude is the [claude] table.
type Claude struct {
	Bin   string `toml:"bin"`
	Model string `toml:"model"`
}

// Editor is the [editor] table.
type Editor struct {
	TmuxWindow string `toml:"tmux_window"`
}

// Default returns the built-in settings.
func Default() *Config {
	o := ui.DefaultOptions()
	return &Config{
		Theme:     ui.DefaultTheme,
		ListState: "open",
		UI: UI{
			Split: o.Split, ShowFiles: o.ShowFiles, Tree: o.Tree,
			FilesWidth: o.FilesWidth, TabWidth: o.TabWidth, StatusSeconds: o.StatusSeconds,
		},
		Claude: Claude{Bin: "claude"},
		Editor: Editor{TmuxWindow: "code"},
	}
}

// Options converts the [ui] table for the model.
func (c *Config) Options() ui.Options { return ui.Options(c.UI) }

// Load returns the defaults with the file at path applied. found is false
// when there is no such file, which is not an error.
func Load(path string) (c *Config, found bool, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	c, err = Parse(string(b))
	if err != nil {
		return nil, true, fmt.Errorf("%s: %w", path, err)
	}
	return c, true, nil
}

// Parse applies src to the defaults and checks the values. Colours and key
// bindings are checked where they are applied.
func Parse(src string) (*Config, error) {
	c := Default()
	md, err := toml.Decode(src, c)
	if err != nil {
		return nil, err
	}
	if un := md.Undecoded(); len(un) > 0 {
		names := make([]string, len(un))
		for i, k := range un {
			names[i] = k.String()
		}
		return nil, fmt.Errorf("unknown setting: %s", strings.Join(names, ", "))
	}
	switch c.ListState {
	case "open", "closed", "merged", "all":
	default:
		return nil, fmt.Errorf("list_state: %q is not one of open, closed, merged, all", c.ListState)
	}
	if c.Syntax != "" && !ui.ValidSyntax(c.Syntax) {
		return nil, fmt.Errorf("syntax: unknown chroma style %q", c.Syntax)
	}
	for _, r := range []struct {
		name        string
		v, min, max int
	}{
		{"ui.files_width", c.UI.FilesWidth, 20, 200},
		{"ui.tab_width", c.UI.TabWidth, 1, 16},
		{"ui.status_seconds", c.UI.StatusSeconds, 1, 3600},
	} {
		if r.v < r.min || r.v > r.max {
			return nil, fmt.Errorf("%s: %d is outside %d-%d", r.name, r.v, r.min, r.max)
		}
	}
	return c, nil
}

// Init writes the template to path, refusing to replace an existing file.
func Init(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(Template())
	return errors.Join(err, f.Close())
}

// Template renders every setting with its default, commented out, so a saved
// copy changes nothing until a line is uncommented. Settings are written as
// "#name = value", explanations as "# text".
func Template() string {
	d := Default()
	var sb strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&sb, format+"\n", a...) }
	p("# ghpr settings. Every line starting with # is off; remove the # in front of a")
	p("# setting to change it. Command line flags and GHPR_* variables win over this file.")
	p("")
	p("# UI theme: %s", strings.Join(ui.ThemeNames(), ", "))
	p("#theme = %q", d.Theme)
	p("# chroma style for code, e.g. dracula, monokai, nord; empty uses the theme's own")
	p("#syntax = %q", d.Syntax)
	p("# pull request list at start: open, closed, merged, all")
	p("#list_state = %q", d.ListState)
	p("\n[ui]")
	p("# start side by side instead of inline")
	p("#split = %v", d.UI.Split)
	p("# show the file list at start, as a directory tree or flat")
	p("#show_files = %v", d.UI.ShowFiles)
	p("#tree = %v", d.UI.Tree)
	p("# width of the file list (narrower in terminals under 100 columns)")
	p("#files_width = %d", d.UI.FilesWidth)
	p("# spaces shown for a tab")
	p("#tab_width = %d", d.UI.TabWidth)
	p("# how long status messages stay up")
	p("#status_seconds = %d", d.UI.StatusSeconds)
	p("\n[claude]")
	p("# Claude Code CLI used to ask about lines, and its model (empty: the CLI's own)")
	p("#bin = %q", d.Claude.Bin)
	p("#model = %q", d.Claude.Model)
	p("\n[editor]")
	p("# tmux window to switch to after opening a file in Neovim; empty stays put")
	p("#tmux_window = %q", d.Editor.TmuxWindow)
	p("\n# Colours replacing the theme's, as #rrggbb. Shown: %s.", d.Theme)
	p("[colors]")
	for _, c := range ui.ThemeColors(d.Theme) {
		p("#%-13s = %q", c.Name, c.Value)
	}
	p("\n# Key bindings. Each action takes a list of keys (an empty list unbinds it), named")
	p("# as `ghpr --debug-keys` shows them: a, A, ctrl+p, shift+tab, enter, esc, up...")
	p("# A key may serve only one action per table.")
	sb.WriteString(keys.TablesTOML("keys.", "#"))
	return sb.String()
}
