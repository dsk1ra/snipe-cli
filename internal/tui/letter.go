package tui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/pipeline/cover"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// letterScreen is behind a row's "letter" action: the cover letter as it stands
// in its .md, and the keys that write, edit and typeset it. Any row with a
// posting has one, whatever the pipeline made of it.
type letterScreen struct {
	l       paths.Layout
	id      int
	title   string
	paths   cover.Paths
	text    string        // the .md, "" before the first letter
	rec     *cover.Letter // how it was written, nil for one written by hand
	backend string        // who writes the next one, and whether it looks the company up
	web     bool
	scroll  int
	busy    string // the step a spawned `snipe cover` is on, "" when idle
}

type letterMsg struct {
	s   *letterScreen
	err error
}

// letterStepMsg is one line of a running `snipe cover`, and how to wait for the
// next. letterDoneMsg is its end.
type letterStepMsg struct {
	id   int
	line string
	next tea.Cmd
}

type letterDoneMsg struct {
	id   int
	note string
	err  error
}

func openLetter(l paths.Layout, c *state.Cache, info rowInfo) tea.Cmd {
	return func() tea.Msg {
		cfg, err := config.Load(l)
		if err != nil {
			return letterMsg{err: err}
		}
		_, p, err := cover.Open(l, c, cfg, info.ID)
		if err != nil {
			return letterMsg{err: err}
		}
		s := &letterScreen{l: l, id: info.ID, title: info.Label, paths: p,
			backend: cfg.Cover.BackendOr(cover.Local), web: cfg.Cover.WebOn()}
		return letterMsg{s: s, err: s.load()}
	}
}

func (s *letterScreen) load() error {
	b, err := os.ReadFile(s.paths.MD)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.text, s.rec = strings.TrimSpace(string(b)), nil
	if s.text != "" {
		if rec, err := cover.Load(s.paths); err == nil {
			s.rec = rec
		}
	}
	return nil
}

var letterKeys = struct {
	Write, Backend, Web, Edit, Typeset, Copy, Open key.Binding
}{
	Write:   key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "write a letter")),
	Backend: key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "local/Claude")),
	Web:     key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "web on/off")),
	Edit:    key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
	Typeset: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rebuild the PDF")),
	Copy:    key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy")),
	Open:    key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open the PDF")),
}

func (s *letterScreen) help() []key.Binding {
	closes := hint("esc", "close")
	switch {
	case s.busy != "":
		return []key.Binding{closes}
	case s.text == "":
		return []key.Binding{letterKeys.Write, letterKeys.Backend, letterKeys.Web, closes}
	}
	return []key.Binding{letterKeys.Edit, letterKeys.Typeset, letterKeys.Copy, letterKeys.Open,
		letterKeys.Write, letterKeys.Backend, letterKeys.Web, closes}
}

func (s *letterScreen) key(k tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(k, key.NewBinding(key.WithKeys("up", "k"))):
		s.scroll = max(0, s.scroll-1)
		return nil
	case key.Matches(k, key.NewBinding(key.WithKeys("down", "j"))):
		s.scroll++ // view clamps it to the text
		return nil
	}
	if s.busy != "" {
		return nil
	}
	switch {
	case key.Matches(k, letterKeys.Write):
		// Both are spelled out: the screen's switches win over profile.yml.
		return s.spawn("starting", "--backend", s.backend, fmt.Sprintf("--no-web=%t", !s.web))
	case key.Matches(k, letterKeys.Backend):
		if s.backend == cover.Local {
			s.backend = cover.Claude
		} else {
			s.backend = cover.Local
		}
		return nil
	case key.Matches(k, letterKeys.Web):
		s.web = !s.web
		return nil
	}
	if s.text == "" {
		return nil // the rest act on a letter
	}
	switch {
	case key.Matches(k, letterKeys.Typeset):
		return s.spawn("typesetting", "--pdf")
	case key.Matches(k, letterKeys.Copy):
		return tea.Batch(tea.SetClipboard(s.text), notef("copied the letter"))
	case key.Matches(k, letterKeys.Open):
		if _, err := os.Stat(s.paths.PDF); err != nil {
			return failf("no PDF yet: r builds it")
		}
		return openExternal(s.paths.PDF)
	case key.Matches(k, letterKeys.Edit):
		return s.edit()
	}
	return nil
}

// edit hands the .md to $EDITOR in this terminal, then typesets what came back.
func (s *letterScreen) edit() tea.Cmd {
	ed := firstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR"))
	if ed == "" {
		return openExternal(s.paths.MD)
	}
	// $EDITOR may carry flags ("code --wait"); the path stays one argument.
	argv := append(strings.Fields(ed), s.paths.MD)
	id := s.id
	return tea.ExecProcess(exec.Command(argv[0], argv[1:]...), func(err error) tea.Msg {
		return letterDoneMsg{id: id, note: "edited: r rebuilds the PDF", err: err}
	})
}

// spawn runs this binary's own `snipe cover`, a line of progress at a time. A
// letter takes a couple of minutes, and a screen that says only "working" for
// that long looks stuck.
func (s *letterScreen) spawn(busy string, args ...string) tea.Cmd {
	s.busy = busy
	l, id := s.l, s.id
	return func() tea.Msg {
		fail := func(err error) tea.Msg { return letterDoneMsg{id: id, err: err} }
		self, err := os.Executable()
		if err != nil {
			return fail(err)
		}
		cmd := exec.Command(self, append([]string{"cover", strconv.Itoa(id)}, args...)...)
		cmd.Dir = l.Code
		r, w := io.Pipe()
		cmd.Stdout, cmd.Stderr = w, w
		if err := cmd.Start(); err != nil {
			return fail(err)
		}
		waited := make(chan error, 1)
		go func() {
			err := cmd.Wait()
			waited <- err
			w.Close()
		}()
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, 1<<20)
		last := ""
		var next func() tea.Msg
		next = func() tea.Msg {
			for sc.Scan() {
				// Steps are indented; the letter that follows them is not, and
				// it is read back from disk.
				if step, ok := strings.CutPrefix(sc.Text(), "  "); ok {
					return letterStepMsg{id: id, line: strings.TrimSpace(step), next: next}
				}
				last = firstNonEmpty(strings.TrimSpace(sc.Text()), last)
			}
			if err := <-waited; err != nil {
				return fail(errors.New(firstNonEmpty(last, err.Error())))
			}
			return letterDoneMsg{id: id, note: fmt.Sprintf("#%d: letter ready", id)}
		}
		return next()
	}
}

func (s *letterScreen) step(m letterStepMsg) tea.Cmd {
	if m.id == s.id {
		s.busy = m.line
	}
	return m.next
}

func (s *letterScreen) done(m letterDoneMsg) tea.Cmd {
	if m.id != s.id {
		return nil // this screen is another offer's
	}
	s.busy = ""
	if err := s.load(); err != nil {
		return failf("%v", err)
	}
	if m.err != nil {
		return failf("%v", m.err)
	}
	return notef("%s", m.note)
}

func (s *letterScreen) view(w, h int) string {
	next := "next: the local model"
	if s.backend == cover.Claude {
		next = "next: Claude, which is sent your CV"
	}
	if s.web {
		next += ", with web research"
	} else {
		next += ", no web research"
	}
	status := next
	switch {
	case s.busy != "":
		status = s.busy + "…"
	case s.rec != nil:
		status = fmt.Sprintf("written %s with %s · %s", s.rec.Date, firstNonEmpty(s.rec.Model, s.rec.Backend), next)
	case s.text != "":
		status = "written by hand · " + next
	}
	head := []string{styHeading.Render(truncate(s.title, w)), styDim.Render(truncate(status, w)), ""}

	measure := min(w, 88) // a letter set across a wide terminal is hard to read
	var lines []string
	if s.text == "" {
		lines = append(lines, "No letter yet. g writes one, b switches between the local model and Claude.")
	} else {
		for _, p := range strings.Split(s.text, "\n") {
			lines = append(lines, strings.Split(wrapText(p, measure), "\n")...)
		}
	}
	lines = append(lines, s.notes(measure)...)

	room := max(1, h-len(head))
	s.scroll = min(s.scroll, max(0, len(lines)-room))
	return strings.Join(append(head, lines[s.scroll:min(len(lines), s.scroll+room)]...), "\n")
}

// notes is what to know before sending it: the company statement the letter
// opens on and its page, and whatever the checks left for a person.
func (s *letterScreen) notes(w int) []string {
	if s.rec == nil {
		return nil
	}
	out := []string{"", styDim.Render(strings.Repeat("─", max(0, w)))}
	add := func(sty func(...string) string, label, text string) {
		for i, ln := range strings.Split(wrapText(text, max(10, w-10)), "\n") {
			if i > 0 {
				label = ""
			}
			out = append(out, sty(fmt.Sprintf("%-10s", label))+ln)
		}
	}
	if n := s.rec.Research.Note; n != "" {
		add(styDim.Render, "research", n)
	}
	for _, q := range s.rec.Research.Quotes {
		if q.ID == s.rec.Plan.Opening.Quote {
			add(styDim.Render, "opens on", q.Text)
			add(styDim.Render, "", q.URL)
		}
	}
	for _, c := range s.rec.Cut {
		add(styWarn.Render, "cut", c)
	}
	for _, i := range s.rec.Issues {
		add(styWarn.Render, "check", strings.TrimSpace(i.Sentence+" ("+i.Problem+")"))
	}
	if len(s.rec.Issues)+len(s.rec.Cut) == 0 {
		add(styOK.Render, "checked", "every figure, product and name is in your CV, the posting or a quoted page")
	}
	return out
}
