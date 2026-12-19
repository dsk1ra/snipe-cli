package claude

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A call may use the tools it names and nothing else, and what it is asked
// about never reaches the command line.
func TestArgs(t *testing.T) {
	a, err := args(Request{System: "rules", User: "my cv", Schema: map[string]string{"type": "object"}})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(a, "--tools"); i < 0 || a[i+1] != "" {
		t.Errorf("no tools asked for, but the flags do not say so: %q", a)
	}
	for _, want := range []string{"--safe-mode", "--strict-mcp-config", "--no-session-persistence"} {
		if !slices.Contains(a, want) {
			t.Errorf("missing %s", want)
		}
	}
	if slices.Contains(a, "--allowedTools") || slices.Contains(a, "--model") || slices.Contains(a, "my cv") {
		t.Errorf("unexpected flags: %q", a)
	}
	a, _ = args(Request{Model: "opus", Tools: []string{"WebSearch", "WebFetch"}})
	if i := slices.Index(a, "--allowedTools"); i < 0 || a[i+1] != "WebSearch,WebFetch" || !slices.Contains(a, "opus") {
		t.Errorf("tools or model lost: %q", a)
	}
}

func TestJSON(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := func(script string) {
		os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"+script), 0o755)
	}
	var out struct{ A string }
	fake(`cat >/dev/null; echo '{"result":"ignored","structured_output":{"A":"structured"}}'`)
	if err := JSON(context.Background(), Request{User: "x"}, &out); err != nil || out.A != "structured" {
		t.Errorf("structured: %q, %v", out.A, err)
	}
	fake(`cat >/dev/null; echo '{"result":"{\"A\":\"plain\"}"}'`)
	if err := JSON(context.Background(), Request{User: "x"}, &out); err != nil || out.A != "plain" {
		t.Errorf("result only: %q, %v", out.A, err)
	}
	fake(`cat >/dev/null; echo '{"is_error":true,"result":"usage limit reached"}'; exit 1`)
	if err := JSON(context.Background(), Request{User: "x"}, &out); err == nil || !strings.Contains(err.Error(), "usage limit reached") {
		t.Errorf("the CLI's own error is lost: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := JSON(context.Background(), Request{User: "x"}, &out); err != ErrMissing {
		t.Errorf("no CLI: %v", err)
	}
}
