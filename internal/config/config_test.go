package config

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"ghpr/internal/keys"
	"ghpr/internal/ui"
)

func TestTemplateMatchesDefaults(t *testing.T) {
	// As saved, the template changes nothing.
	c, err := Parse(Template())
	if err != nil {
		t.Fatal(err)
	}
	if c.UI != Default().UI || len(c.Colors) != 0 {
		t.Fatalf("template should be inert: %+v", c)
	}
	// With every setting uncommented it spells out the defaults.
	c, err = Parse(regexp.MustCompile(`(?m)^#(\w+ *=)`).ReplaceAllString(Template(), "$1"))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(ui.ThemeColors(ui.DefaultTheme)); len(c.Colors) != n || n == 0 {
		t.Fatalf("colours = %d, want %d", len(c.Colors), n)
	}
	km := keys.Default()
	if err := km.ApplyTables(c.Keys); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(km, keys.Default()) {
		t.Fatal("template keys differ from the defaults")
	}
	c.Colors, c.Keys = nil, nil
	if !reflect.DeepEqual(c, Default()) {
		t.Fatalf("got %+v", c)
	}
}

func TestParse(t *testing.T) {
	c, err := Parse("theme = \"solarized-dark\"\n[ui]\nsplit = true\nfiles_width = 50\n[keys.diff]\nfocus = [\";\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "solarized-dark" || !c.UI.Split || c.UI.FilesWidth != 50 || !c.UI.Tree || c.Keys["diff"]["focus"] == nil {
		t.Fatalf("got %+v", c)
	}
	for src, want := range map[string]string{
		"them = \"x\"":             "unknown setting: them",
		"[ui]\nsplitt = true":      "ui.splitt",
		"[ui]\ntab_width = 0":      "ui.tab_width",
		"list_state = \"draft\"":   "list_state",
		"syntax = \"no-such-one\"": "unknown chroma style",
	} {
		if _, err := Parse(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", src, err, want)
		}
	}
}

func TestLoadAndInit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", File)
	if _, found, err := Load(path); err != nil || found {
		t.Fatalf("missing file: found=%v err=%v", found, err)
	}
	if err := Init(path); err != nil {
		t.Fatal(err)
	}
	if _, found, err := Load(path); err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if err := os.WriteFile(path, []byte("theme = \"mine\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Init(path); err == nil {
		t.Fatal("Init must not replace an existing file")
	}
}
