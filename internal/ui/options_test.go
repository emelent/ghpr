package ui

import (
	"testing"
	"time"

	"charm.land/lipgloss/v2"
)

func TestSetOptions(t *testing.T) {
	t.Cleanup(func() { tabWidth = DefaultOptions().TabWidth })
	m := newTestModel(t)
	if m.filesWidth() != 34 || m.statusTimeout != 5*time.Second {
		t.Fatalf("defaults: width=%d timeout=%v", m.filesWidth(), m.statusTimeout)
	}
	m.SetOptions(Options{Split: true, ShowFiles: true, FilesWidth: 50, TabWidth: 2, StatusSeconds: 9})
	if !m.split || m.tree || m.filesWidth() != 50 || m.statusTimeout != 9*time.Second || expandTabs("\tx") != "  x" {
		t.Fatalf("options not applied: width=%d timeout=%v", m.filesWidth(), m.statusTimeout)
	}
	// A wide file list never takes more than half the window.
	m.filesW = 200
	if m.filesWidth() != m.width/2 {
		t.Fatalf("width=%d of %d", m.filesWidth(), m.width)
	}
}

func TestThemeColorOverrides(t *testing.T) {
	t.Cleanup(func() { _ = ApplyTheme(DefaultTheme) })
	if err := ApplyThemeColors("", map[string]string{"accent": "#ff00ff"}); err != nil {
		t.Fatal(err)
	}
	if colAccent != lipgloss.Color("#ff00ff") || colWarn != lipgloss.Color("#d29922") {
		t.Fatalf("accent=%v warn=%v", colAccent, colWarn)
	}
	for _, bad := range []map[string]string{{"acent": "#ff00ff"}, {"accent": "pink"}, {"accent": "#ff"}} {
		if err := ApplyThemeColors("", bad); err == nil {
			t.Errorf("%v should be refused", bad)
		}
	}
	// Overrides do not leak into the theme itself.
	if err := ApplyTheme(DefaultTheme); err != nil || colAccent != lipgloss.Color("#79c0ff") {
		t.Fatalf("accent=%v err=%v", colAccent, err)
	}
}
