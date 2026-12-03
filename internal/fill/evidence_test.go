package fill

import (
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
	got := EvidencedSkills(rows, nil, []string{"Google and PostgreSQL, good C++ work"}, "", 0)
	if len(got) != 1 || got[0].Items != "C++" {
		t.Errorf("want only C++, got %+v", got)
	}
	if got := EvidencedSkills(rows, nil, []string{"Google, PostgreSQL, good"}, "", 0); len(got) != 0 {
		t.Errorf("row should drop, got %+v", got)
	}
}

func TestAlternativesAndSymbols(t *testing.T) {
	rows := []SkillRow{{"Security", "OAuth 2.0 / OIDC, AWS (EKS, EC2, S3), Node.js, CI/CD, C#, Kubernetes (working knowledge)"}}
	ev := []string{"Issued OAuth 2.0 tokens; ran pods on eks; shipped Node.js and CI/CD; built in C#."}
	got := EvidencedSkills(rows, nil, ev, "", 0)
	// Items print reduced to what the page proves: EKS alone, not AWS (EKS, ...).
	want := "OAuth 2.0, EKS, Node.js, CI/CD, C#"
	if len(got) != 1 || got[0].Items != want {
		t.Errorf("got %+v, want %q", got, want)
	}
	// "knowledge" prose must not prove Kubernetes
	if got := EvidencedSkills(rows, nil, []string{"working knowledge"}, "", 0); len(got) != 0 {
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
	got := EvidencedSkills(rows, nil, ev, "", 0)
	if len(got) != 4 || got[0].Category != "Languages" || got[3].Category != "CatC" {
		t.Errorf("got %+v", got)
	}
}

func TestBackFillAddsProvenAndPostingNamedItem(t *testing.T) {
	master := []SkillRow{{"Cloud", "AWS, Terraform, Kafka"}, {"Languages", "Go"}}
	picks := []SkillRow{{"Cloud", "AWS, Azure"}}
	ev := []string{"Ran AWS and Terraform and Kafka and Go"}
	got := EvidencedSkills(picks, master, ev, "We use Terraform and Go", 0)
	if len(got) != 2 || got[0].Category != "Languages" || got[0].Items != "Go" {
		t.Fatalf("Languages not created first: %+v", got)
	}
	// Terraform is proven and named; Kafka is proven but not in the posting;
	// Azure is in the picks but unproven.
	if got[1].Items != "AWS, Terraform" {
		t.Errorf("got %q", got[1].Items)
	}
	// Never twice: a second pass over the same picks adds nothing.
	if got := EvidencedSkills([]SkillRow{{"Cloud", "AWS, Terraform"}}, master, ev, "Terraform", 0); got[0].Items != "AWS, Terraform" {
		t.Errorf("duplicated: %+v", got)
	}
}

func TestNoJDTextMeansNoBackFill(t *testing.T) {
	master := []SkillRow{{"Cloud", "AWS, Terraform"}}
	got := EvidencedSkills([]SkillRow{{"Cloud", "AWS"}}, master, []string{"AWS Terraform"}, "", 0)
	if len(got) != 1 || got[0].Items != "AWS" {
		t.Errorf("got %+v", got)
	}
}

// HP: five rows survived and the cap cut Security by position although the
// posting asks for OAuth.
func TestCapKeepsPostingNamedRowOverPosition(t *testing.T) {
	picks := []SkillRow{
		{"Languages", "Go"},
		{"Backend", "gRPC"},
		{"Cloud", "AWS, Docker"},
		{"Data", "PostgreSQL, Redis, SQLite"},
		{"Security", "OAuth 2.0 / OIDC"},
	}
	ev := []string{"Go gRPC AWS Docker PostgreSQL Redis SQLite OAuth 2.0 tokens"}
	got := EvidencedSkills(picks, picks, ev, "Needs OAuth 2.0 and AWS", 0)
	var cats []string
	for _, r := range got {
		cats = append(cats, r.Category)
	}
	// Backend and Data name nothing in the posting; Data has more items, so it
	// takes the last slot, and original order is kept.
	if want := "Languages,Cloud,Data,Security"; strings.Join(cats, ",") != want {
		t.Errorf("rows %v, want %s", cats, want)
	}
}

// The HP and Constructor line: whole master items came back, repeating AWS and
// CI/CD and printing sub-items the page never mentions.
func TestBackFillPrintsReducedItemsOnce(t *testing.T) {
	master := []SkillRow{{"Cloud, Platform & Reliability",
		"AWS, Docker, AWS (EKS, EC2, Lambda, S3, RDS, DynamoDB, SQS, IAM), CI/CD (GitHub Actions, Jenkins)"}}
	picks := []SkillRow{{"Cloud, Platform & Reliability", "AWS, Docker"}}
	ev := []string{"Ran AWS and Docker pipelines: CI/CD on GitHub Actions"}
	got := EvidencedSkills(picks, master, ev, "AWS, Docker, CI/CD, GitHub Actions", 0)
	if len(got) != 1 || got[0].Items != "AWS, Docker, CI/CD (GitHub Actions)" {
		t.Errorf("got %+v", got)
	}
}

func TestAlternativesKeepOnlyProvenSide(t *testing.T) {
	got := EvidencedSkills([]SkillRow{{"Security", "OAuth 2.0 / OIDC"}}, nil, []string{"DPoP-bound OAuth 2.0 tokens"}, "", 0)
	if len(got) != 1 || got[0].Items != "OAuth 2.0" {
		t.Errorf("got %+v", got)
	}
}
