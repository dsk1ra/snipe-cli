package fill

import "testing"

// A project meta line may drop its badge and keep the tech list and period.
func TestProjectMetaWithoutBadge(t *testing.T) {
	cv := "## Projects\n\n" +
		"**Store Platform**\n\n" +
		"Java 21, Kafka, PostgreSQL | 2025\n\n" +
		"github.com/example/store\n" +
		"- Sustained 8,000 orders/second at p99 under 1.5 s\n" +
		"**Re:Link**\n\n" +
		"**Honours Dissertation** | Rust, Tokio | 2025 - 2026\n" +
		"- Fuzzed the protocol parser with cargo-fuzz\n"
	ps := ParseCV(cv).Projects
	if len(ps) != 2 {
		t.Fatalf("parsed %d projects, want 2: %+v", len(ps), ps)
	}
	if p := ps[0]; p.Badge != "" || p.Tech != "Java 21, Kafka, PostgreSQL" || p.Period != "2025" {
		t.Errorf("bare meta line: %+v", p)
	}
	if p := ps[1]; p.Badge != "Honours Dissertation" || p.Tech != "Rust, Tokio" || p.Period != "2025 - 2026" {
		t.Errorf("badged meta line: %+v", p)
	}
	if b := ps[0].Bullets; len(b) != 1 {
		t.Errorf("bullets %q, want the one under the meta line", b)
	}
}
