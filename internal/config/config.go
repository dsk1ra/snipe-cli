// Package config loads the user layer: cv.md, config/profile.md and
// config/profile.yml.
//
// These are never auto-updated. All personalisation lives here, and
// config/profile.md is a hard runtime dependency of Phases 1 and 2.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/text"
)

// OutsideTargets is the archetype the model falls back to when nothing fits.
const OutsideTargets = "Outside targets"

type Config struct {
	CV         string // cv.md, cleaned for prompts
	CVRaw      string // cv.md verbatim, for the rules that read its structure
	ProfileMD  string // config/profile.md
	ProfileYML string // config/profile.yml, raw text
	Archetypes []string
	// fit is each archetype's `fit` tier from profile.yml, read by NorthStar.
	fit        map[string]string
	Comp       *text.CompTargets
	Thresholds Thresholds
	Candidate  Candidate
	Goals      Goals
	// PinnedProjects ship whatever the posting scores them. A deliberate
	// override of the relevance ranker, so it belongs in the user layer.
	PinnedProjects []string
	// PinnedBullets are kept, and printed first in their entry, whatever the
	// posting scores them (cv.pinned_bullets, substrings of the bullet text).
	PinnedBullets []string
	// MaxBullets caps the bullets of any entry whose title contains the key
	// (cv.max_bullets).
	MaxBullets map[string]int
	// Cover is profile.yml's cover_letter block.
	Cover Cover
	// Aliases are config/skills.yml's approved spellings of a cv.md skill item,
	// keyed by the item lowercased. The tailored CV prints whichever spelling the
	// posting uses. Nil when the file is absent.
	Aliases map[string][]string
	// Concepts are config/skills.yml's one-hop links from a word a posting uses
	// for a practice ("NoSQL", "well-tested") to the cv.md skill items that are
	// that practice. Unlike an alias, the concept never reaches the page: the
	// items print in cv.md's spelling. Keyed as written. Nil when absent.
	Concepts map[string][]string
}

// Cover is how cover letters are written (profile.yml's cover_letter block).
// Every field is optional and `snipe cover` has a flag for the ones that vary.
type Cover struct {
	Backend     string `yaml:"backend"`      // "local" (default) or "claude"
	Model       string `yaml:"model"`        // the local writer; "" is the built-in choice
	ClaudeModel string `yaml:"claude_model"` // "" is the CLI's default
	Web         *bool  `yaml:"web"`          // research the company online; default true
	// NoticeDays is nil when the profile does not say, and then the letter does
	// not either. 0 is "can start immediately".
	NoticeDays *int `yaml:"notice_period_days"`
}

// BackendOr is the configured backend, or def.
func (c Cover) BackendOr(def string) string {
	if c.Backend == "" {
		return def
	}
	return c.Backend
}

// WebOn reports whether letters research the company online: yes unless told not to.
func (c Cover) WebOn() bool { return c.Web == nil || *c.Web }

// Goals are the targets the queue's side panel measures the day against.
//
// Daily scans is the input, daily and weekly applications the output. Three
// numbers rather than one per bucket: the panel is 17 columns wide, and a fourth
// bar costs two lines to say what the other three already do.
type Goals struct {
	DailyScans    int `yaml:"daily_scans"`
	DailyApplied  int `yaml:"daily_applications"`
	WeeklyApplied int `yaml:"weekly_applications"`
}

// DefaultGoals is what the panel measures against until profile.yml says
// otherwise. Taken from this tree's own record, where the busy days run 20–33
// scans and the quiet ones 1–4: ten is a day worth having rather than a day to
// despair at.
var DefaultGoals = Goals{DailyScans: 10, DailyApplied: 5, WeeklyApplied: 25}

// Candidate is the header block of the CV: profile.yml's `candidate:` map.
type Candidate struct {
	FullName string `yaml:"full_name"`
	Email    scalar `yaml:"email"`
	Phone    scalar `yaml:"phone"`
	Location string `yaml:"location"`
	LinkedIn scalar `yaml:"linkedin"`
	GitHub   scalar `yaml:"github"`
}

// scalar takes a YAML scalar of any type as text.
//
// An unquoted `phone: +441234567890` is a YAML integer, and unmarshalling it
// into a string fails — which would abort the whole profile decode, silently
// taking the archetype list and the score threshold with it, since Load ignores
// that error by design.
type scalar string

func (s *scalar) UnmarshalYAML(b []byte) error {
	*s = scalar(strings.Trim(strings.TrimSpace(string(b)), `"'`))
	return nil
}

func (s scalar) String() string { return string(s) }

// Thresholds are the profile's own gates, overriding the built-in defaults.
type Thresholds struct {
	AutoPDFScore float64
}

type profileDoc struct {
	TargetRoles struct {
		Archetypes []archetype `yaml:"archetypes"`
	} `yaml:"target_roles"`
	AutoPDFScoreThreshold float64   `yaml:"auto_pdf_score_threshold"`
	Candidate             Candidate `yaml:"candidate"`
	Goals                 Goals     `yaml:"goals"`
	Cover                 Cover     `yaml:"cover_letter"`
	CV                    struct {
		PinnedProjects []string       `yaml:"pinned_projects"`
		PinnedBullets  []string       `yaml:"pinned_bullets"`
		MaxBullets     map[string]int `yaml:"max_bullets"`
	} `yaml:"cv"`
}

// archetype is either a bare string or a mapping with a name. Both spellings
// appear in real profiles.
type archetype struct {
	Name string
	Fit  string
}

func (a *archetype) UnmarshalYAML(b []byte) error {
	var s string
	if err := yaml.Unmarshal(b, &s); err == nil {
		a.Name = s
		return nil
	}
	var m struct {
		Name string `yaml:"name"`
		Fit  string `yaml:"fit"`
	}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return err
	}
	a.Name, a.Fit = m.Name, m.Fit
	return nil
}

func Load(l paths.Layout) (*Config, error) {
	raw, err := os.ReadFile(l.CV())
	if err != nil {
		if _, old := os.Stat(filepath.Join(l.Home, "cv.md")); old == nil {
			return nil, fmt.Errorf("cv.md now lives in config/: run snipe doctor for the moves")
		}
		return nil, fmt.Errorf("cv.md is required: %w", err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return nil, fmt.Errorf("cv.md is empty (%s)", l.CV())
	}
	c := &Config{
		CVRaw: strings.TrimSpace(string(raw)),
		CV:    text.CleanCV(strings.TrimSpace(string(raw))),
	}
	c.ProfileMD = readSafe(l.ProfileMD())
	c.ProfileYML = readSafe(l.ProfileYML())
	c.Comp = text.ParseCompTargets(c.ProfileYML)
	c.Thresholds.AutoPDFScore = 3.0
	c.Goals = DefaultGoals

	var doc profileDoc
	if yaml.Unmarshal([]byte(c.ProfileYML), &doc) == nil {
		c.fit = map[string]string{}
		for _, a := range doc.TargetRoles.Archetypes {
			if a.Name != "" {
				c.Archetypes = append(c.Archetypes, a.Name)
				c.fit[a.Name] = strings.ToLower(strings.TrimSpace(a.Fit))
			}
		}
		if doc.AutoPDFScoreThreshold > 0 {
			c.Thresholds.AutoPDFScore = doc.AutoPDFScoreThreshold
		}
		// Per field, so a profile that sets one goal does not zero the other
		// two back to nothing.
		if doc.Goals.DailyScans > 0 {
			c.Goals.DailyScans = doc.Goals.DailyScans
		}
		if doc.Goals.DailyApplied > 0 {
			c.Goals.DailyApplied = doc.Goals.DailyApplied
		}
		if doc.Goals.WeeklyApplied > 0 {
			c.Goals.WeeklyApplied = doc.Goals.WeeklyApplied
		}
		c.Candidate = doc.Candidate
		c.Cover = doc.Cover
		c.PinnedProjects = doc.CV.PinnedProjects
		c.PinnedBullets = doc.CV.PinnedBullets
		c.MaxBullets = doc.CV.MaxBullets
	}

	var skills struct {
		Aliases  map[string][]string `yaml:"aliases"`
		Concepts map[string][]string `yaml:"concepts"`
	}
	if b, err := os.ReadFile(l.SkillsYML()); err == nil {
		// Unlike profile.yml a broken skills.yml is reported, not ignored: the
		// file exists only to be read, and a typo silently dropping every alias
		// looks exactly like the aliases not mattering.
		if err := yaml.Unmarshal(b, &skills); err != nil {
			return nil, fmt.Errorf("%s: %w", l.SkillsYML(), err)
		}
		for item, forms := range skills.Aliases {
			if c.Aliases == nil {
				c.Aliases = map[string][]string{}
			}
			key := strings.ToLower(strings.TrimSpace(item))
			c.Aliases[key] = append(c.Aliases[key], forms...)
		}
		c.Concepts = skills.Concepts
	}
	return c, nil
}

// ArchetypeEnum constrains the model's archetype field to the profile's own
// list, plus the escape hatch.
//
// As free text this field was the single biggest source of bad scores: 27% of a
// 144-offer corpus came back "Outside targets" — 38 of those 39 with north_star
// 1–2, i.e. straight into the P1 gate — including roles whose title matched a
// primary archetype almost word for word. profile.yml and profile.md may also
// punctuate the same archetype differently, so the model had no single list to
// match against and bailed out. The grammar decides now, and profile.yml is the
// one source.
//
// Returns nil when the profile is missing or unparseable, in which case the
// caller must leave the field as free text rather than constraining it to a
// wrong list.
func (c *Config) ArchetypeEnum() []string {
	if len(c.Archetypes) == 0 {
		return nil
	}
	return append(append([]string{}, c.Archetypes...), OutsideTargets)
}

// NorthStar is the north_star dimension for an archetype, read from its `fit`
// tier in profile.yml rather than asked of the model.
//
// The model was doing this lookup anyway: over 167 enum-era scores every
// `primary` archetype scored 5 and `secondary` scored 3 in 11 of 16. Seniority
// stretch, the other half of the old rubric, is applied after this by the
// seniority caps in code.
//
// An archetype with no tier is a target the profile lists without ranking, so it
// counts as primary. With no archetype list at all there is nothing to measure
// fit against, and the dimension stays neutral.
func (c *Config) NorthStar(archetype string) int {
	if len(c.Archetypes) == 0 {
		return 3
	}
	fit, listed := c.fit[archetype]
	switch {
	case !listed:
		return 1 // Outside targets, or a label the profile does not list
	case fit == "secondary":
		return 3
	case fit == "adjacent":
		return 2
	}
	return 5
}

// Hash fingerprints the CV, for cache keys that must invalidate when it changes.
func (c *Config) Hash() string {
	sum := sha256.Sum256([]byte(c.CVRaw))
	return hex.EncodeToString(sum[:])[:16]
}

func readSafe(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Prompt reads a system prompt, preferring a gitignored personal override.
//
// The shipped *.md is a generic placeholder; *.local.md holds the real metrics.
// Every prompt in the pipeline follows this rule.
//
// The file is returned verbatim. Phase 1's prompt is a whole file on both sides,
// so its trailing newline is part of it; the Phase 2 prompts were extracted from
// array literals that were joined without one, so those callers use PromptLine.
func Prompt(l paths.Layout, name string) (string, error) {
	local := strings.TrimSuffix(name, ".md") + ".local.md"
	if b, err := os.ReadFile(l.Prompt(local)); err == nil {
		return string(b), nil
	}
	b, err := os.ReadFile(l.Prompt(name))
	if err != nil {
		return "", fmt.Errorf("prompt %s not found: %w", name, err)
	}
	return string(b), nil
}

// PromptLines is Prompt without the file's trailing newline.
//
// The Phase 2 prompts live in files here but were built by joining an array of
// lines in the Node implementation, which produces no trailing newline. One
// stray byte changes the prompt, and a changed prompt changes the output — this
// showed up as a one-character length difference in the request dump and
// visibly different prose downstream. Trimming here rather than storing files
// without a final newline keeps them ordinary text files that an editor cannot
// silently "fix".
func PromptLines(l paths.Layout, name string) (string, error) {
	s, err := Prompt(l, name)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(s, "\n"), nil
}

// LoadDotEnv reads KEY=value lines from .env into the process environment.
//
// Only the provider layer needs it, and only for portal scanning, but it runs
// at startup so os.Getenv is the single way anything reads a key. An existing
// environment variable always wins: exporting one for a single run is how you
// override the file, and silently losing that would be surprising.
//
// Deliberately not a dotenv library. This file is one key today and the format
// it needs is KEY=value with optional quotes and # comments. A dependency for
// twenty lines is a dependency to keep updated.
//
// Missing or unreadable is not an error. A checkout with no .env is the normal
// case: without a key the Apify providers sit out and everything else runs.
func LoadDotEnv(path string) {
	f, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(f), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) > 1 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if k == "" || os.Getenv(k) != "" {
			continue
		}
		_ = os.Setenv(k, v)
	}
}
