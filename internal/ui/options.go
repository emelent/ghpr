package ui

import (
	"strings"
	"time"

	"github.com/alecthomas/chroma/v2/styles"
)

// Options are the layout settings a user can change in config.toml. The
// field list mirrors config.UI.
type Options struct {
	Split         bool
	ShowFiles     bool
	Tree          bool
	FilesWidth    int
	TabWidth      int
	StatusSeconds int
}

// DefaultOptions returns the built-in layout.
func DefaultOptions() Options {
	return Options{ShowFiles: true, Tree: true, FilesWidth: 34, TabWidth: 4, StatusSeconds: 5}
}

// tabWidth is how many spaces expandTabs shows for a tab.
var tabWidth = DefaultOptions().TabWidth

// SetOptions installs the layout settings; call it before the program runs.
func (m *Model) SetOptions(o Options) {
	m.split, m.showFiles, m.tree = o.Split, o.ShowFiles, o.Tree
	m.filesW = o.FilesWidth
	m.statusTimeout = time.Duration(o.StatusSeconds) * time.Second
	tabWidth = o.TabWidth
}

// ValidSyntax reports whether chroma has a style of that name.
func ValidSyntax(name string) bool {
	for _, n := range styles.Names() {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}
