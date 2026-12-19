package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsk1ra/snipe-cli/internal/config"
	"github.com/dsk1ra/snipe-cli/internal/config/paths"
	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// tab is what the root delegates to. Update returns whether it consumed the
// message; anything it declines falls through to the global keymap.
//
// This one interface is the whole navigation model. There is no global focus
// state: the root knows which tab is active, each tab knows what is focused
// inside it, and neither can contradict the other.
type tab interface {
	Update(tea.Msg) (bool, tea.Cmd)
	View() string
	setSize(w, h int)
	setSnapshot(snapshot)
	setFrame(int)
	ShortHelp() []key.Binding
	FullHelp() [][]key.Binding
	Title() string
	// Badge is the count the tab bar shows after the title, 0 for none. Only the
	// tab holding the data can answer, and no one else may compute one — that is
	// how two places end up disagreeing about how many follow-ups are due.
	Badge() int
}

type Model struct {
	l     paths.Layout
	cache *state.Cache
	keys  globalKeys
	help  help.Model

	// queue is tabs[0], kept typed because the reader pane and the modal
	// screens live on it and the root routes their messages there by hand.
	queue *queueTab
	// watch decides whether a poll has anything to re-read. It is the model's
	// rather than the poll's because a Cmd runs in its own goroutine and is
	// built fresh every tick.
	watch *watcher

	tabs     []tab
	active   int
	showHelp bool

	note   msg
	noteAt time.Time
	frame  int

	// fromTab is the tab the reader pane was opened from, or -1. The pane lives
	// on the queue, and every tab can open one — so closing it has to go back
	// where it was asked for rather than stranding you on the queue.
	fromTab int

	width, height int
	snap          snapshot
}

func New(l paths.Layout) *Model {
	c := state.NewCache()
	g := goalsFor(l)
	act := newActivityTab(l, c)
	act.goals = g
	m := &Model{
		l: l, cache: c,
		keys:    newGlobalKeys(),
		help:    help.New(),
		watch:   newWatcher(),
		fromTab: -1,
	}
	m.queue = newQueueTab(l, c, g)
	m.tabs = []tab{m.queue, act, newFollowupsTab(l, c)}
	return m
}

// goalsFor reads the targets out of profile.yml, falling back to the defaults.
//
// Soft on purpose. config.Load treats a missing cv.md as fatal because the
// pipeline cannot run without one, but the TUI can — and refusing to start the
// only screen that would have told you what is missing helps nobody.
func goalsFor(l paths.Layout) config.Goals {
	if cfg, err := config.Load(l); err == nil {
		return cfg.Goals
	}
	return config.DefaultGoals
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(pollCmd(m.l, m.cache, m.watch), tickCmd(false))
}

func (m *Model) Update(raw tea.Msg) (tea.Model, tea.Cmd) {
	switch t := raw.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = t.Width, t.Height
		m.help.SetWidth(max(1, t.Width-2))
		m.resizeTabs()
		return m, nil

	case snapshotMsg:
		m.snap = snapshot(t)
		for _, tb := range m.tabs {
			tb.setSnapshot(m.snap)
		}
		if m.snap.err != nil {
			m.setNote(msg{text: m.snap.err.Error(), isErr: true})
		}
		return m, nil

	case tickMsg:
		m.frame++
		for _, tb := range m.tabs {
			tb.setFrame(m.frame)
		}
		// The footer message is feedback on the last keypress, not a log: it is
		// swept, with no countdown. The sweep rides this tick, so a message
		// lives 5 s plus at most one tick.
		if m.note.text != "" && time.Since(m.noteAt) >= msgTTL {
			m.note = msg{}
		}
		// Fast ticks are for the spinners, and only a live run has any. In slow
		// mode every tick IS a poll interval, so both halves of this read disk
		// once a second whatever the rate.
		animating := m.snap.running
		if !animating || m.frame%framesPerPoll == 0 {
			return m, tea.Batch(pollCmd(m.l, m.cache, m.watch), tickCmd(animating))
		}
		return m, tickCmd(animating)

	case detailMsg:
		// Routed to the queue rather than delegated to the active tab. The
		// reader pane lives there, and Update only ever reaches the tab you are
		// on — which is why `o` on the follow-ups board used to open nothing at
		// all: it produced this message and nobody was listening.
		_, cmd := m.queue.Update(t)
		if m.queue.detailOpen && m.active != 0 {
			m.fromTab = m.active
			m.setTab(0)
		}
		return m, cmd

	case reviewMsg, reviewDoneMsg, tailorMsg, tailorOpMsg, letterMsg, letterStepMsg, letterDoneMsg, ledgerMsg:
		// The skills screen lives on the queue, like the reader pane; a key
		// that changed tabs before the files were read must not drop it.
		_, cmd := m.queue.Update(t)
		return m, cmd

	case refreshMsg:
		// Something the UI is waiting on changed out of process — a spawned run
		// taking the lock. Nothing to say, only something to look at again.
		return m, pollCmd(m.l, m.cache, m.watch)

	case msg:
		m.setNote(t)
		// Re-read now rather than at the next tick. An action writes its change
		// to disk BEFORE it reports, and everything the panes draw comes from
		// the snapshot — so without this the queue sat a whole poll behind
		// itself: the note said "running #123" while the list still said
		// "Nothing yet". Navigation felt instant by comparison because it only
		// ever moves an in-memory cursor.
		//
		// One line covers every action because every action reports through a
		// msg and nothing else produces one. A poll is 4–13 ms over a few
		// hundred cached artifacts, so the extra read is not worth conditioning.
		return m, pollCmd(m.l, m.cache, m.watch)
	}

	key, isKey := raw.(tea.KeyPressMsg)
	// Caps Lock or a switched layout must not stop a shortcut. One rewrite
	// here, before any tab sees the key, rather than one per binding.
	if isKey && !(m.active == 0 && m.queue.typing()) {
		key = asUS(key)
		raw = key
	}

	// The help overlay is closed by the next keypress — Ctrl-C excepted, since
	// a help screen must not trap a quit.
	if m.showHelp && isKey {
		if key.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.showHelp = false
		return m, nil
	}

	// Delegate first. The globals are the fallback, not the gate.
	if handled, cmd := m.tabs[m.active].Update(raw); handled {
		if m.fromTab >= 0 && !m.queue.detailOpen {
			m.setTab(m.fromTab) // the key that closed a borrowed reader
			m.fromTab = -1
		}
		return m, cmd
	}
	if !isKey {
		return m, nil
	}
	return m, m.globalKey(key)
}

func (m *Model) globalKey(k tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(k, m.keys.Quit):
		return tea.Quit
	case key.Matches(k, m.keys.Help):
		m.showHelp = true
		return nil
	case key.Matches(k, m.keys.NextTab):
		m.setTab(m.active + 1)
		return nil
	case key.Matches(k, m.keys.PrevTab):
		m.setTab(m.active - 1)
		return nil
	case key.Matches(k, m.keys.Tab1):
		m.setTab(0)
		return nil
	case key.Matches(k, m.keys.Tab2):
		m.setTab(1)
		return nil
	case key.Matches(k, m.keys.Tab3):
		m.setTab(2)
		return nil
	}
	return nil
}

func (m *Model) setTab(i int) {
	n := len(m.tabs)
	m.active = ((i % n) + n) % n
	m.note = msg{}
}

func (m *Model) setNote(n msg) {
	m.note = n
	m.noteAt = time.Now()
}

// bodyHeight is the screen minus the chrome: the header, the rule under it when
// there is room for one, and the footer.
//
// Read by both resizeTabs and View, so the height a tab is given is the height
// it is drawn into. Two expressions is how those drift.
func (m *Model) bodyHeight() int {
	return max(1, m.height-2-m.gutter())
}

// gutter is one when there is room to spend a row on the rule and a column
// either side of the body, zero when there is not. Below that the chrome costs
// more than it gives, and a four-row terminal still renders something usable.
func (m *Model) gutter() int {
	if m.height >= 8 && m.width >= 24 {
		return 1
	}
	return 0
}

func (m *Model) resizeTabs() {
	for _, tb := range m.tabs {
		tb.setSize(max(1, m.width-2*m.gutter()), m.bodyHeight())
	}
}

func (m *Model) View() tea.View {
	if m.width == 0 {
		v := tea.NewView("")
		v.AltScreen = true
		return v
	}
	var body string
	if m.showHelp {
		body = m.helpView()
	} else {
		body = m.tabs[m.active].View()
	}
	// The body is held to exactly the space it was allotted — padded when it
	// draws less, truncated when it draws more. Both halves matter and neither
	// tab can do it for itself: an empty queue drew three lines and left the
	// hints stranded mid-screen, while a short terminal drew ten into five and
	// pushed the footer off the bottom.
	h := m.bodyHeight()
	parts := []string{m.header()}
	if m.gutter() > 0 {
		parts = append(parts, styDim.Render(strings.Repeat("─", m.width)))
	}
	parts = append(parts,
		lipgloss.NewStyle().Padding(0, m.gutter()).Width(m.width).Height(h).
			MaxWidth(m.width).MaxHeight(h).Render(body),
		m.footer())

	v := tea.NewView(clampWidth(lipgloss.JoinVertical(lipgloss.Left, parts...), m.width))
	// v2 declares the terminal mode on the view rather than as a program
	// option, so the alt screen lives here.
	v.AltScreen = true
	return v
}

// clampWidth truncates every line to the terminal width.
//
// One guarantee in one place, rather than making six components each defend
// against a pathological size. It also contains a property of JoinVertical that
// is easy to miss: it pads every line to the width of the widest one, so a
// single overflowing component pushes the whole layout past the edge and wraps
// it — which looks like every pane is broken rather than one.
func clampWidth(s string, w int) string {
	if w <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if lipgloss.Width(line) > w {
			lines[i] = truncate(line, w)
		}
	}
	return strings.Join(lines, "\n")
}

// header is the one line of chrome: the tabs on the left, what the pipeline is
// doing on the right. The run belongs here rather than on the queue because it
// goes on whichever tab is showing.
//
// The wordmark is the first thing to go when the line is short, the run status
// the second; the tabs are the part that is navigation.
func (m *Model) header() string {
	parts := make([]string, 0, len(m.tabs))
	for i, tb := range m.tabs {
		t := tb.Title()
		label := strings.ToUpper(t[:1]) + t[1:]
		if i == m.active {
			label = styTabOn.Render(label)
		} else {
			label = styTabOff.Render(label)
		}
		if b := tb.Badge(); b > 0 {
			label += " " + styAccent.Render(fmt.Sprint(b))
		}
		parts = append(parts, label)
	}
	tabs := strings.Join(parts, "   ")
	pad := strings.Repeat(" ", m.gutter())
	w := m.width - 2*m.gutter()

	left, right := styHeading.Render("snipe")+"    "+tabs, m.runStatus()
	if lipgloss.Width(left)+2+lipgloss.Width(right) > w {
		left = tabs
	}
	if lipgloss.Width(left)+2+lipgloss.Width(right) > w {
		return pad + truncate(left, w)
	}
	return pad + spread(left, right, w)
}

// runStatus is the pipeline in a few words: whether a run holds the lock, how
// much is queued behind it, and what a stopped run left half done.
func (m *Model) runStatus() string {
	var parts []string
	if m.snap.running {
		parts = append(parts, styAccent.Render(spinnerFrames[m.frame%len(spinnerFrames)]+" running"))
	}
	if n := len(m.snap.queue); n > 0 {
		parts = append(parts, fmt.Sprintf("%d queued", n))
	}
	if n := len(m.snap.paused); n > 0 {
		parts = append(parts, styWarn.Render(fmt.Sprintf("%d paused", n)))
	}
	if len(parts) == 0 {
		return styDim.Render("idle")
	}
	return strings.Join(parts, styDim.Render(" · "))
}

// footer carries the contextual hint on the left and the last keypress's
// feedback on the right. Both come from one place: the hint is rendered from
// the focused component's own bindings, so it cannot drift from what the keys
// actually do.
//
// The message is the answer to what was just pressed, so it is never cut for
// the hint: the hint gives up bindings to make room.
func (m *Model) footer() string {
	pad := strings.Repeat(" ", m.gutter())
	w := m.width - 2*m.gutter()
	if w < 1 {
		return ""
	}
	if m.note.text == "" {
		return pad + m.hint(w)
	}
	sty := styFaint
	if m.note.isErr {
		sty = styErr
	}
	right := sty.Render(truncate(m.note.text, w))
	hint := m.hint(w - lipgloss.Width(right) - 2)
	if hint == "" {
		return pad + right
	}
	return pad + spread(hint, right, w)
}

// hint is as many of the active tab's bindings as fit in room, always ending in
// "? keys", the one that explains the rest.
//
// bubbles' help truncates to a width too, but lets a binding through whenever
// its ellipsis would not fit, which is the narrow terminal this is for.
func (m *Model) hint(room int) string {
	h := m.help
	h.SetWidth(0) // one binding at a time, never truncated
	last := h.ShortHelpView([]key.Binding{m.keys.Help})
	if lipgloss.Width(last) > room {
		return ""
	}
	sep := h.Styles.ShortSeparator.Inline(true).Render(h.ShortSeparator)
	out := ""
	for _, b := range m.tabs[m.active].ShortHelp() {
		item := h.ShortHelpView([]key.Binding{b}) + sep
		if !b.Enabled() || lipgloss.Width(out+item+last) > room {
			break
		}
		out += item
	}
	return out + last
}

// helpView is the ? overlay: every binding the active tab knows about, plus the
// globals. Same key.Binding values the footer renders, so there is exactly one
// list to maintain.
func (m *Model) helpView() string {
	groups := append(m.tabs[m.active].FullHelp(), []key.Binding{
		m.keys.PrevTab, m.keys.NextTab, m.keys.Tab1, m.keys.Tab2, m.keys.Tab3, m.keys.Quit,
	})
	return m.help.FullHelpView(groups)
}
