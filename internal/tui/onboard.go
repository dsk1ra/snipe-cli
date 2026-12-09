package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// Profile is what onboarding asks for: the CV's header, and the name the PDFs
// are saved under.
type Profile struct {
	First, Last, Phone, Email, LinkedIn string
}

func (p Profile) FullName() string { return p.First + " " + p.Last }

var onboardFields = []struct{ label, placeholder string }{
	{"First name", "Jane"},
	{"Surname", "Doe"},
	{"Phone", "+44 7700 900000"},
	{"Email", "jane.doe@example.com"},
	{"LinkedIn", "linkedin.com/in/janedoe"},
}

// check is the form's validation: names and a real email are required, phone
// and LinkedIn are not.
func (p Profile) check() error {
	if p.First == "" || p.Last == "" {
		return errors.New("first name and surname are required")
	}
	if strings.ContainsAny(p.FullName(), `/\`) {
		return errors.New("a name cannot contain / or \\")
	}
	if a, err := mail.ParseAddress(p.Email); err != nil || a.Address != p.Email {
		return errors.New("email does not look like an address")
	}
	return nil
}

type onboardModel struct {
	in    []textinput.Model
	focus int
	err   string
	done  bool
	width int
}

func newOnboard() *onboardModel {
	m := &onboardModel{}
	for _, f := range onboardFields {
		t := textinput.New()
		t.Prompt = ""
		t.Placeholder = f.placeholder
		t.CharLimit = 120
		t.SetWidth(40)
		m.in = append(m.in, t)
	}
	m.in[0].Focus()
	return m
}

func (m *onboardModel) profile() Profile {
	v := func(i int) string { return strings.TrimSpace(m.in[i].Value()) }
	return Profile{First: v(0), Last: v(1), Phone: v(2), Email: v(3), LinkedIn: v(4)}
}

func (m *onboardModel) Init() tea.Cmd { return nil }

func (m *onboardModel) move(d int) tea.Cmd {
	m.in[m.focus].Blur()
	m.focus = (m.focus + d + len(m.in)) % len(m.in)
	return m.in[m.focus].Focus()
}

func (m *onboardModel) Update(raw tea.Msg) (tea.Model, tea.Cmd) {
	switch t := raw.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		return m, nil
	case tea.KeyPressMsg:
		switch t.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "tab", "down":
			return m, m.move(1)
		case "shift+tab", "up":
			return m, m.move(-1)
		case "enter":
			if m.focus < len(m.in)-1 {
				return m, m.move(1)
			}
			if err := m.profile().check(); err != nil {
				m.err = err.Error()
				return m, nil
			}
			m.done = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.in[m.focus], cmd = m.in[m.focus].Update(raw)
	return m, cmd
}

func (m *onboardModel) View() tea.View {
	var b strings.Builder
	b.WriteString(styAccent.Bold(true).Render("snipe") + styDim.Render(" · first run") + "\n\n")
	b.WriteString(styHeading.Render("Who is this CV for?") + "\n")
	b.WriteString(styFaint.Render("This becomes the header of cv.md and the name of every PDF.") + "\n\n")
	for i, f := range onboardFields {
		bar, label := "  ", styDim.Render(fmt.Sprintf("%-11s", f.label))
		if i == m.focus {
			bar, label = styAccent.Render("▌ "), styRowOn.Render(fmt.Sprintf("%-11s", f.label))
		}
		b.WriteString(bar + label + "  " + m.in[i].View() + "\n")
	}
	b.WriteString("\n")
	if p := m.profile(); p.First != "" && p.Last != "" {
		b.WriteString(styFaint.Render("PDFs will be saved as ") + styOK.Render(pdfName(p.FullName())) + "\n")
	}
	if m.err != "" {
		b.WriteString(styErr.Render(m.err) + "\n")
	}
	b.WriteString("\n" + styDim.Render("tab/↑↓ move · enter next/save · esc quit"))
	v := tea.NewView(lipgloss.NewStyle().Padding(1, 2).Render(b.String()))
	v.AltScreen = true
	return v
}

// pdfName mirrors phase3's file naming, for the preview line.
func pdfName(full string) string { return strings.Join(strings.Fields(full), "-") + "-CV.pdf" }

// Onboard runs the first-run form and writes cv.md and profile.yml's candidate
// block from it. ok is false when the form was quit without saving.
func Onboard(l paths.Layout) (ok bool, err error) {
	m := newOnboard()
	if _, err := tea.NewProgram(m).Run(); err != nil {
		return false, err
	}
	if !m.done {
		return false, nil
	}
	return true, WriteProfile(l, m.profile())
}

// WriteProfile creates cv.md from p and sets profile.yml's candidate block,
// starting profile.yml from the example when there is none. An existing cv.md
// is never overwritten.
func WriteProfile(l paths.Layout, p Profile) error {
	if err := os.MkdirAll(filepath.Dir(l.CV()), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(l.CV(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(cvSkeleton(p)); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	yml, err := os.ReadFile(l.ProfileYML())
	if errors.Is(err, os.ErrNotExist) {
		yml, err = os.ReadFile(filepath.Join(l.Code, "config", "profile.example.yml"))
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.ProfileYML()), 0o755); err != nil {
		return err
	}
	return state.WriteAtomic(l.ProfileYML(), []byte(setCandidate(string(yml), p)))
}

// cvSkeleton is cv.md's header and the section headings the parser looks for,
// in the same bold-heading form the pipeline is tuned on.
func cvSkeleton(p Profile) string {
	contact := []string{"**Email:** " + p.Email}
	if p.Phone != "" {
		contact = append(contact, "**Phone:** "+p.Phone)
	}
	if p.LinkedIn != "" {
		contact = append(contact, "**LinkedIn:** "+p.LinkedIn)
	}
	return "**" + p.FullName() + "**\n\n" + strings.Join(contact, " | ") + "\n\n" +
		"**Experience**\n\n**Projects**\n\n**Education**\n\n**Skills**\n"
}

// candidateRe is the top-level `candidate:` key and every indented or blank
// line under it.
var candidateRe = regexp.MustCompile(`(?m)^candidate:[ \t]*\n(?:[ \t]+.*\n|[ \t]*\n)*`)

// setCandidate replaces yml's candidate block with p, or prepends one. The
// whole block goes, so the example's placeholder github and portfolio do not
// end up on a real CV.
func setCandidate(yml string, p Profile) string {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) } // JSON strings are YAML strings
	block := "candidate:\n" +
		"  full_name: " + q(p.FullName()) + "\n" +
		"  email: " + q(p.Email) + "\n" +
		"  phone: " + q(p.Phone) + "\n" +
		"  linkedin: " + q(p.LinkedIn) + "\n\n"
	if loc := candidateRe.FindStringIndex(yml); loc != nil {
		return yml[:loc[0]] + block + yml[loc[1]:]
	}
	return block + yml
}
