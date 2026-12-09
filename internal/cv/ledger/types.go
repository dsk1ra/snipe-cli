// Package ledger is the fact ledger: every claim cv.md makes, entry by entry,
// with the technologies and figures each one names. Phase 1's stack cap reads
// the technologies, and the user approves or rejects each fact in the TUI.
package ledger

// Ledger is batch/state/cv-ledger.json. It carries approvals, so it lives in
// state/ and is never rebuilt from scratch: Build merges into the old one.
type Ledger struct {
	CVHash   string              `json:"cv_hash"`
	Entries  []Entry             `json:"entries"`
	Entities map[string][]string `json:"entities"` // canonical name → surface forms
}

type Entry struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"` // "experience" | "project"
	Title      string   `json:"title"`
	Qualifiers []string `json:"qualifiers,omitempty"` // "Supervised Project"
	Bullets    []Bullet `json:"bullets"`
}

type Bullet struct {
	Hash   string `json:"hash"` // sha1 of Text; the key approvals hang on
	Text   string `json:"text"`
	Render *bool  `json:"render,omitempty"` // nil = true; false for article-digest lines
	Facts  []Fact `json:"facts"`
}

type Fact struct {
	ID       string   `json:"id"` // "<entry>/<n><letter>"
	Text     string   `json:"text"`
	Entities []string `json:"entities,omitempty"`
	Figures  []string `json:"figures,omitempty"`
	MustKeep bool     `json:"must_keep,omitempty"`
	Status   string   `json:"status,omitempty"` // "" = pending review, "approved", "rejected"
}
