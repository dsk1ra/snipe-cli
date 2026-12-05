package phase3

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config"
)

// Before a CV exists the preview ranks against all of cv.md, so it prints what
// cv.md proves and leads with what the posting names.
func TestPreviewSkillsRanksAgainstWholeCV(t *testing.T) {
	cfg := &config.Config{CVRaw: "## Experience\n\n### Engineer\n**Acme Ltd** — London | 2024\n- Built Go services on Kafka and Postgres\n\n" +
		"## Skills\n\n**Languages:** Go, Rust\n**Backend:** Kafka, gRPC\n**Data:** Postgres, Redis\n"}
	got := fmt.Sprint(PreviewSkills(cfg, "We want Kafka"))
	if !strings.Contains(got, "Kafka") || strings.Contains(got, "Rust") {
		t.Errorf("got %v", got)
	}
}
