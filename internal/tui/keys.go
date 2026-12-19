package tui

import (
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbletea/v2"
)

// Every key in the app is declared once, as a key.Binding carrying its own help
// text. The footer hint and the ? overlay both render from these bindings, so
// they cannot drift from what the keys do.

// uaKeys is the Ukrainian ЙЦУКЕН layout read back as the US key in the same
// place, so a layout switched by accident still drives the app. Only the keys
// that type a letter: the UA "." and "," sit on US / and ?, but a US . and ,
// are bindings of their own, so those two cannot be told apart.
// ponytail: Ukrainian only. Any layout would need the kitty "report all keys
// as escape codes" mode for Key.BaseCode, which reworks every keypress.
var uaKeys = map[rune]rune{
	'й': 'q', 'ц': 'w', 'у': 'e', 'к': 'r', 'е': 't', 'н': 'y', 'г': 'u', 'ш': 'i', 'щ': 'o', 'з': 'p',
	'ф': 'a', 'і': 's', 'в': 'd', 'а': 'f', 'п': 'g', 'р': 'h', 'о': 'j', 'л': 'k', 'д': 'l',
	'я': 'z', 'ч': 'x', 'с': 'c', 'м': 'v', 'и': 'b', 'т': 'n', 'ь': 'm', 'б': ',', 'ю': '.',
}

// asUS is the keypress as it would have arrived on a US layout with Caps Lock
// off. A terminal sends Caps Lock's Q exactly as it sends Shift-Q, so no
// binding may be an uppercase letter: it would be unreachable.
//
// Code is mapped too because a terminal speaking the kitty protocol sends
// ctrl+с, not ctrl+c, on a Cyrillic layout.
func asUS(k tea.KeyPressMsg) tea.KeyPressMsg {
	us := func(r rune) rune {
		if u, ok := uaKeys[unicode.ToLower(r)]; ok {
			return u
		}
		if r >= 'A' && r <= 'Z' {
			return unicode.ToLower(r)
		}
		return r
	}
	k.Code = us(k.Code)
	if r := []rune(k.Text); len(r) == 1 {
		k.Text = string(us(r[0]))
	}
	return k
}

type globalKeys struct {
	NextTab key.Binding
	PrevTab key.Binding
	Tab1    key.Binding
	Tab2    key.Binding
	Tab3    key.Binding
	Help    key.Binding
	Quit    key.Binding
}

func newGlobalKeys() globalKeys {
	return globalKeys{
		NextTab: key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→", "next tab")),
		PrevTab: key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←", "prev tab")),
		Tab1:    key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "queue")),
		Tab2:    key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "activity")),
		Tab3:    key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "follow-ups")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
		Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// queueKeys are one key per thing a row or the run can be asked to do. Nothing
// is walked to: the arrows move between rows and tabs and do nothing else.
type queueKeys struct {
	Up         key.Binding
	Down       key.Binding
	PageUp     key.Binding
	PageDown   key.Binding
	Filter     key.Binding
	FilterBack key.Binding
	Out        key.Binding
	Fire       key.Binding // Enter: what the row made
	Open       key.Binding
	Skills     key.Binding
	Tailor     key.Binding
	Letter     key.Binding
	Ledger     key.Binding
	Applied    key.Binding
	Skip       key.Binding
	Yes        key.Binding
	No         key.Binding
	Compose    key.Binding
	Slash      key.Binding
	Find       key.Binding
	Run        key.Binding
	Stop       key.Binding
	Pause      key.Binding
	// Retry and Debug live inside a failed row's error view, where the reason
	// for pressing either is on screen.
	Retry key.Binding
	Debug key.Binding
}

func newQueueKeys() queueKeys {
	return queueKeys{
		Up:         key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑", "up")),
		Down:       key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓", "down")),
		PageUp:     key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		PageDown:   key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down")),
		Filter:     key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "filter")),
		FilterBack: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous filter")),
		Out:        key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "show everything")),
		Fire:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "CV folder")),
		Open:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "posting")),
		Skills:     key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "review skills")),
		Tailor:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tailor")),
		Letter:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "cover letter")),
		// g, not a shifted letter: Caps Lock folds an L into l (see asUS), and a
		// terminal that drops the modifier sends a plain l too — both next tab.
		// shift+l is what a terminal that reports keys without their text sends.
		Ledger:  key.NewBinding(key.WithKeys("g", "shift+l"), key.WithHelp("g", "fact ledger")),
		Applied: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "applied")),
		Skip:    key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "skip")),
		Yes:     key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "evaluate anyway")),
		No:      key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "dismiss the gate")),
		// A paste lands in the composer from anywhere; i is for typing into it.
		Compose: key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "type a JD")),
		// The palette: the CLI subcommands that have no key of their own. See
		// paletteCmds.
		Slash: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "command")),
		// Fuzzy filter over the list. ctrl+f as well as f, because f is what the
		// hands reach for and ctrl+f is what everything else in the world binds.
		Find: key.NewBinding(key.WithKeys("f", "ctrl+f"), key.WithHelp("f", "find")),
		Run:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "run")),
		// Pause drops the stage in flight; Stop lets it finish first. Both resume
		// with r, and the difference is only whether that one model call is redone.
		Stop:  key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "stop after this stage")),
		Pause: key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pause")),
		Retry: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "retry")),
		Debug: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "open its input")),
	}
}

type activityKeys struct {
	Toggle key.Binding
	Prev   key.Binding
	Next   key.Binding
}

func newActivityKeys() activityKeys {
	return activityKeys{
		// Not j/k: those are down/up in both other tabs, and a key that moves
		// the cursor in two places and switches the series in a third is a key
		// nobody can hold in their hands. tab is free here and already means
		// "cycle" in the queue.
		Toggle: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "scans ⇄ apps")),
		Prev:   key.NewBinding(key.WithKeys("<", ","), key.WithHelp("<", "prev year")),
		Next:   key.NewBinding(key.WithKeys(">", "."), key.WithHelp(">", "next year")),
	}
}

type followupKeys struct {
	Up        key.Binding
	Down      key.Binding
	Nudged    key.Binding
	Rejected  key.Binding
	Proceeded key.Binding
	Undo      key.Binding
	Open      key.Binding
}

func newFollowupKeys() followupKeys {
	return followupKeys{
		Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑", "up")),
		Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓", "down")),
		Nudged:    key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "nudged")),
		Rejected:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rejected")),
		Proceeded: key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "proceeded")),
		Undo:      key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "undo")),
		Open:      key.NewBinding(key.WithKeys("enter", "o"), key.WithHelp("enter", "open report")),
	}
}
