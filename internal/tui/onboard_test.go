package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
)

func TestWriteProfile(t *testing.T) {
	dir := t.TempDir()
	l := paths.Layout{Home: dir, Code: dir}
	os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	example := "# head\n\ncandidate:\n  full_name: \"Jane Smith\"\n  github: \"github.com/janesmith\"\n\ntarget_roles:\n  primary:\n    - \"X\"\n"
	os.WriteFile(filepath.Join(dir, "config", "profile.example.yml"), []byte(example), 0o644)

	p := Profile{First: "Alice", Last: "Bob", Phone: "+441234567890", Email: "alice@example.com", LinkedIn: "linkedin.com/in/ab"}
	if err := p.check(); err != nil {
		t.Fatal(err)
	}
	if err := WriteProfile(l, p); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(l)
	if err != nil {
		t.Fatal(err)
	}
	if c := cfg.Candidate; c.FullName != "Alice Bob" || c.Phone != "+441234567890" || c.GitHub != "" {
		t.Errorf("candidate = %+v", c)
	}
	yml, _ := os.ReadFile(l.ProfileYML())
	if !strings.Contains(string(yml), "target_roles:") || strings.Contains(string(yml), "Jane") {
		t.Errorf("profile.yml:\n%s", yml)
	}
	if !strings.HasPrefix(cfg.CVRaw, "**Alice Bob**") {
		t.Errorf("cv.md:\n%s", cfg.CVRaw)
	}
	if WriteProfile(l, p) == nil {
		t.Error("second WriteProfile overwrote cv.md")
	}
	if pdfName(p.FullName()) != "Alice-Bob-CV.pdf" {
		t.Error(pdfName(p.FullName()))
	}
	for _, bad := range []Profile{{First: "A", Email: "a@b.c"}, {First: "A", Last: "B", Email: "nope"}, {First: "../x", Last: "B", Email: "a@b.c"}} {
		if bad.check() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// A data home apart from the checkout (SNIPE_HOME) starts with no config/, and
// cv.md is written into it.
func TestWriteProfileIntoAnEmptyHome(t *testing.T) {
	l := paths.Layout{Home: t.TempDir(), Code: t.TempDir()}
	p := Profile{First: "Alice", Last: "Bob", Phone: "+441234567890", Email: "alice@example.com", LinkedIn: "linkedin.com/in/ab"}
	if err := WriteProfile(l, p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.CV()); err != nil {
		t.Fatal(err)
	}
}
