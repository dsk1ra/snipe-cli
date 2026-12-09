package tui

import (
	"regexp"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// The row shapes the queue's tests are made of, one per kind.

func doneRow(id int) state.Row {
	return state.Row{ID: id, P1Status: state.P1Scored, P2Status: state.P2Evaled,
		ReportNum: strconv.Itoa(100 + id), P3Status: state.P3Completed}
}

func failedRow(id int) state.Row {
	return state.Row{ID: id, P1Status: state.P1Scored, P2Status: state.P2Failed}
}

func gatedRow(id int) state.Row {
	return state.Row{ID: id, P1Status: state.P1Scored, P1Score: "2.0", P2Status: state.P2Gated}
}

// flightRow is open and unfinished: scored, with no eval behind it.
func flightRow(id int) state.Row { return state.Row{ID: id, P1Status: state.P1Scored} }

func nowForTest() time.Time { return time.Now() }

// keyMsg builds the KeyPressMsg a terminal would deliver for a key name.
func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "up", "down", "left", "right", "enter", "esc", "tab", "backspace", "delete", "space":
		return tea.KeyPressMsg{Code: named[s]}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+f":
		return tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	}
	return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
}

var named = map[string]rune{
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab,
	"backspace": tea.KeyBackspace, "delete": tea.KeyDelete, "space": tea.KeySpace,
}

// ansiRe matches an SGR colour sequence. Tests assert on what a row SAYS; the
// colours are asserted separately where they carry meaning of their own.
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }
