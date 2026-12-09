package fill

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/config"
)

func evidenceCV(skills ...SkillRow) CV {
	return CV{
		Exp:    []Exp{{Role: "Engineer", Company: "Acme", Period: "2024 – Present"}},
		Skills: skills,
	}
}

func renderSkills(cv CV, c Content, opt Opts) string {
	return Render("{{SKILLS}}", cv, c, config.Candidate{}, opt)
}

func acme(bullets ...string) Content {
	return Content{Experience: []ContentExp{{Company: "Acme", Bullets: bullets}}}
}

func TestSkillWithoutBulletDisappears(t *testing.T) {
	cv := evidenceCV(
		SkillRow{"Languages", "Go"},
		SkillRow{"Testing & Ways of Working", "TDD, code review, unit testing"},
	)
	out := renderSkills(cv, acme("Wrote Go services"), Opts{})
	if strings.Contains(out, "Testing") || strings.Contains(out, "TDD") {
		t.Errorf("unsupported row survived:\n%s", out)
	}
	if !strings.Contains(out, "Go") {
		t.Errorf("proven row lost:\n%s", out)
	}
}

func TestWholeWordOnly(t *testing.T) {
	rows := []SkillRow{{"Languages", "Go, SQL, C, C++"}}
	got := EvidencedSkills(rows, []string{"Google and PostgreSQL, good C++ work"}, 0)
	if len(got) != 1 || got[0].Items != "C++" {
		t.Errorf("want only C++, got %+v", got)
	}
	if got := EvidencedSkills(rows, []string{"Google, PostgreSQL, good"}, 0); len(got) != 0 {
		t.Errorf("row should drop, got %+v", got)
	}
}

func TestAlternativesAndSymbols(t *testing.T) {
	rows := []SkillRow{{"Security", "OAuth 2.0 / OIDC, AWS (EKS, EC2, S3), Node.js, CI/CD, C#, Kubernetes (working knowledge)"}}
	ev := []string{"Issued OAuth 2.0 tokens; ran pods on eks; shipped Node.js and CI/CD; built in C#."}
	got := EvidencedSkills(rows, ev, 0)
	// Items print reduced to what the page proves: EKS alone, not AWS (EKS, ...).
	want := "OAuth 2.0, EKS, Node.js, CI/CD, C#"
	if len(got) != 1 || got[0].Items != want {
		t.Errorf("got %+v, want %q", got, want)
	}
	// "knowledge" prose must not prove Kubernetes
	if got := EvidencedSkills(rows, []string{"working knowledge"}, 0); len(got) != 0 {
		t.Errorf("prose parenthesis proved an item: %+v", got)
	}
}

func TestProjectTechLineIsEvidence(t *testing.T) {
	cv := evidenceCV(SkillRow{"Languages", "Rust"})
	cv.Projects = []Project{{Name: "snipe", Tech: "Rust, SQLite"}}
	c := Content{Projects: []byte(`[{"name":"snipe","bullets":["built a tool"]}]`)}
	if out := renderSkills(cv, c, Opts{}); !strings.Contains(out, "Rust") {
		t.Errorf("tech line did not prove Rust:\n%s", out)
	}
}

func TestSkillProvenOnlyByTruncatedBulletIsDropped(t *testing.T) {
	cv := evidenceCV(SkillRow{"Languages", "Go"}, SkillRow{"Security", "Okta"})
	c := acme("Wrote Go services", "Rolled out Okta SSO")
	if out := renderSkills(cv, c, Opts{MaxBullets: 2}); !strings.Contains(out, "Okta") {
		t.Fatalf("Okta should be proven at 2 bullets:\n%s", out)
	}
	if out := renderSkills(cv, c, Opts{MaxBullets: 1}); strings.Contains(out, "Okta") {
		t.Errorf("Okta survived its bullet being truncated:\n%s", out)
	}
}

func TestAtMostFourRowsLanguagesFirst(t *testing.T) {
	var rows []SkillRow
	for _, c := range []string{"A", "B", "C", "D", "E"} {
		rows = append(rows, SkillRow{"Cat" + c, "tool" + c})
	}
	rows = append(rows, SkillRow{"Languages", "Go"})
	ev := []string{"toolA toolB toolC toolD toolE Go"}
	got := EvidencedSkills(rows, ev, 0)
	if len(got) != 4 || got[0].Category != "Languages" || got[3].Category != "CatC" {
		t.Errorf("got %+v", got)
	}
}

func rows(rs []SkillRow) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Category+": "+r.Items)
	}
	return strings.Join(out, " | ")
}

// Named items print past the target; bullets beat tech lines for the rest, in
// cv.md order; a concept the posting uses lifts a tech-only item; the named row
// leads with what the posting named, and a row of one takes its next best.
func TestRankedBlockFillsToTarget(t *testing.T) {
	var master []SkillRow
	for r := 0; r < 4; r++ {
		var its []string
		for i := 1; i <= 5; i++ {
			its = append(its, fmt.Sprintf("Tool%02d", r*5+i))
		}
		master = append(master, SkillRow{fmt.Sprintf("Row%d", r+1), strings.Join(its, ", ")})
	}
	bullet := "Shipped Tool01 Tool02 Tool03 Tool04 Tool05 Tool06 Tool07 Tool08 Tool09 Tool10"
	tech := "Tool11, Tool12, Tool13, Tool14, Tool15, Tool16, Tool17, Tool18, Tool19, Tool20"
	opt := Opts{JDText: "We use Tool20 for stream processing", Concepts: map[string][]string{"stream processing": {"Tool18"}}}
	got := rankSkills(master, []string{bullet, tech}, map[string]bool{tech: true}, opt)
	want := "Row1: Tool01, Tool02, Tool03, Tool04, Tool05 | Row2: Tool06, Tool07, Tool08, Tool09, Tool10 | " +
		"Row3: Tool11, Tool12, Tool13, Tool14 | Row4: Tool20, Tool18"
	if rows(got) != want {
		t.Errorf("got  %s\nwant %s", rows(got), want)
	}
	opt.Concepts = nil
	got = rankSkills(master, []string{bullet, tech}, map[string]bool{tech: true}, opt)
	if want := "Row4: Tool20, Tool16"; !strings.HasSuffix(rows(got), want) {
		t.Errorf("single row not topped up: %s", rows(got))
	}
}

// "Kafka" on the page proves Apache Kafka, and the posting's "RESTful APIs"
// prints for REST, which the page proves in cv.md's spelling.
func TestAliasProvesAndSpells(t *testing.T) {
	master := []SkillRow{{"Backend", "Apache Kafka, REST, gRPC"}}
	aliases := map[string][]string{"apache kafka": {"Kafka"}, "rest": {"RESTful APIs"}}
	ev := []string{"Streamed events through Kafka; built REST endpoints"}
	got := rankSkills(master, ev, nil, Opts{JDText: "RESTful APIs and Kafka", Aliases: aliases})
	if rows(got) != "Backend: Kafka, RESTful APIs" {
		t.Errorf("got %s", rows(got))
	}
	// An alias keyed by one form names the item but does not respell it: RDS's
	// "relational databases" must not print in place of AWS.
	master = []SkillRow{{"Cloud", "AWS (EKS, RDS), Docker"}}
	aliases = map[string][]string{"rds": {"relational databases"}}
	got = rankSkills(master, []string{"Ran RDS on AWS with Docker"}, nil, Opts{JDText: "relational databases", Aliases: aliases})
	if rows(got) != "Cloud: AWS (RDS), Docker" {
		t.Errorf("form-keyed alias: got %s", rows(got))
	}
	// A hyphen is a space: the posting's "zero-trust" names Zero Trust.
	master = []SkillRow{{"Security", "Zero Trust, PKCE"}}
	got = rankSkills(master, []string{"Built the Zero Trust login with PKCE"}, nil, Opts{JDText: "zero-trust networking"})
	if rows(got) != "Security: Zero Trust, PKCE" {
		t.Errorf("hyphen: got %s", rows(got))
	}
}

// A named item opens a sixth row unless the ladder caps the rows.
func TestNamedItemOpensRowPastTheCap(t *testing.T) {
	var master []SkillRow
	var ev, jd []string
	for i := 1; i <= 6; i++ {
		master = append(master, SkillRow{fmt.Sprintf("Row%d", i), fmt.Sprintf("Named%d, Extra%d", i, i)})
		ev = append(ev, fmt.Sprintf("Named%d Extra%d", i, i))
		jd = append(jd, fmt.Sprintf("Named%d", i))
	}
	opt := Opts{JDText: strings.Join(jd, " ")}
	if got := rankSkills(master, ev, nil, opt); len(got) != 6 {
		t.Errorf("want 6 rows, got %s", rows(got))
	}
	opt.MaxSkills = 5
	if got := rankSkills(master, ev, nil, opt); len(got) != 5 {
		t.Errorf("ladder cap 5: got %s", rows(got))
	}
}

// HP: the Security row holding the posting's OAuth must survive a 4-row cap;
// Backend, left with one unnamed item, goes.
func TestCapKeepsPostingNamedRowOverPosition(t *testing.T) {
	master := []SkillRow{
		{"Languages", "Go"},
		{"Backend", "gRPC"},
		{"Cloud", "AWS, Docker"},
		{"Data", "PostgreSQL, Redis, SQLite"},
		{"Security", "OAuth 2.0 / OIDC"},
	}
	ev := []string{"Go gRPC AWS Docker PostgreSQL Redis SQLite OAuth 2.0 tokens"}
	got := rankSkills(master, ev, nil, Opts{JDText: "Needs OAuth 2.0 and AWS", MaxSkills: 4})
	if want := "Languages: Go | Cloud: AWS, Docker | Security: OAuth 2.0"; rows(got) != want {
		t.Errorf("got  %s\nwant %s", rows(got), want)
	}
}

// The HP and Constructor line: whole master items came back, repeating AWS and
// CI/CD and printing sub-items the page never mentions.
func TestRankedItemsPrintReducedAndOnce(t *testing.T) {
	master := []SkillRow{{"Cloud, Platform & Reliability",
		"AWS, Docker, AWS (EKS, EC2, Lambda, S3, RDS, DynamoDB, SQS, IAM), CI/CD (GitHub Actions, Jenkins)"}}
	ev := []string{"Ran AWS and Docker pipelines: CI/CD on GitHub Actions"}
	got := rankSkills(master, ev, nil, Opts{JDText: "AWS, Docker, CI/CD, GitHub Actions"})
	if len(got) != 1 || got[0].Items != "AWS, Docker, CI/CD (GitHub Actions)" {
		t.Errorf("got %+v", got)
	}
}

func TestAlternativesKeepOnlyProvenSide(t *testing.T) {
	got := EvidencedSkills([]SkillRow{{"Security", "OAuth 2.0 / OIDC"}}, []string{"DPoP-bound OAuth 2.0 tokens"}, 0)
	if len(got) != 1 || got[0].Items != "OAuth 2.0" {
		t.Errorf("got %+v", got)
	}
}

// An unnamed item that would wrap its row onto a second line goes to another
// row; a named one wraps it anyway.
func TestUnnamedItemDoesNotWrapRow(t *testing.T) {
	long := strings.Repeat("x", 40)
	master := []SkillRow{{"Backend", "Alpha" + long + ", Beta" + long + ", Gamma"}, {"Data", "Delta, Epsilon"}}
	ev := []string{"Alpha" + long + " Beta" + long + " Gamma Delta Epsilon"}
	got := rows(rankSkills(master, ev, nil, Opts{JDText: "unrelated"}))
	if want := "Backend: Alpha" + long + ", Beta" + long + " | Data: Delta, Epsilon"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	got = rows(rankSkills(master, ev, nil, Opts{JDText: "we use Gamma"}))
	if !strings.Contains(got, "Gamma") {
		t.Errorf("named item cut: %s", got)
	}
}

// A row dropped for holding one item gives its place to an item in a row that
// stayed: the first pass stops at 16 with Solo, dropping it leaves 15, and the
// best item left (a tech-line one) takes the slot.
func TestDroppedRowSlotIsRefilled(t *testing.T) {
	master := []SkillRow{
		{"Row1", "A1, A2, A3, A4, A5, T1, T2"},
		{"Row2", "B1, B2, B3, B4, B5, B6, B7"},
		{"Lone", "Solo"},
		{"Row3", "C1, C2, C3"},
	}
	bullet := "A1 A2 A3 A4 A5 B1 B2 B3 B4 B5 B6 B7 Solo C1 C2 C3"
	tech := "T1, T2"
	got := rows(rankSkills(master, []string{bullet, tech}, map[string]bool{tech: true}, Opts{JDText: "unrelated"}))
	if want := "Row1: A1, A2, A3, A4, A5, T1 | Row2: B1, B2, B3, B4, B5, B6, B7 | Row3: C1, C2, C3"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
