package phase3

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config"
)

// A pin naming an Experience entry pins nothing, so it has to be reported like
// any other stale pin, and once per run rather than once per offer.
func TestBuildWarnsOnceAboutAPinNoProjectMatches(t *testing.T) {
	cv := "**Experience**\n\n**Zero Trust Analytics**\n**MongoDB** | 2024\n- Built it\n\n" +
		"**Projects**\n\n**Re:Link**\n**Dissertation** | Rust | 2025\n- Built a tool\n"
	tl := &Tailor{Cfg: &config.Config{CVRaw: cv, PinnedProjects: []string{"Re:Link", "Zero Trust"}}}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	tl.buildAt(nil, "", 0)
	tl.buildAt(nil, "", 0)
	os.Stdout = old
	w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(string(out), "matches no project") != 1 || !strings.Contains(string(out), `"zero trust"`) {
		t.Fatalf("want one warning, for the Experience-only pin:\n%s", out)
	}
}
