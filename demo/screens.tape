# screens.tape — the README gallery. Stills only; the gif output is a throwaway.
#
#   bash demo/record.sh screens
#
# VHS takes a Screenshot at the start of the *next* command, so every one is
# followed by a short Sleep — without it the shot lands one keypress late, which
# is how a "queue" screenshot ends up showing the Activity tab.

Output demo/.sandbox/screens.gif

Set Shell bash
Set FontFamily "JetBrainsMono Nerd Font"
Set FontSize 18
Set Width 1380
Set Height 820
Set Padding 20
Set Margin 0
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set WindowBarSize 36

# Without cv.md the binary starts on the first-run form, as cmdTUI does.
Hide
Type "cd demo/.sandbox && export PATH=$PWD/bin:$PATH && rm config/cv.md && clear" Enter
Type "snipe" Enter
Sleep 3s
Show

# 1 · the first-run form, filled in up to the last field
Type "Alex"
Enter
Type "Candidate"
Enter
Type "+44 7700 900123"
Enter
Type "alex.candidate@example.com"
Enter
Type "linkedin.com/in/alexcandidate"
Sleep 1s
Screenshot demo/screens/onboard.png
Sleep 500ms
Enter
Sleep 2s

# 2 · the queue, all offers. The cursor opens on the newest row.
Sleep 1s
Screenshot demo/screens/queue.png
Sleep 500ms


# 3 · the command palette, mid-command; Enter runs the scan, which queues two
Type "/"
Sleep 500ms
Type "sc"
Sleep 1500ms
Screenshot demo/screens/palette.png
Sleep 500ms
Enter
Sleep 6s
Escape
Sleep 1s

# 4 · a failed row's error in the reader. f finds the row, Enter keeps the filter.
Type "f"
Type "orbital"
Enter
Sleep 500ms
Enter
Sleep 2s
Screenshot demo/screens/error.png
Sleep 500ms
Escape
Sleep 500ms
Escape
Sleep 500ms

# 5 · a run in flight: r drains the two the scan queued. j walks the cursor
# down to the newest row so the rows being worked are in view.
Type "jjjj"
Sleep 300ms
Type "r"
Sleep 6s
Screenshot demo/screens/running.png
Sleep 500ms

# 6 · the activity tab
Type "2"
Sleep 2500ms
Screenshot demo/screens/activity.png
Sleep 500ms

# 7 · the follow-up board, then a report from it
Type "3"
Sleep 3s
Screenshot demo/screens/followups.png
Sleep 500ms
Enter
Sleep 2500ms
Screenshot demo/screens/report.png
Sleep 500ms
Escape
Sleep 500ms

# 8 · the key reference
Type "1"
Type "?"
Sleep 2s
Screenshot demo/screens/keys.png
Sleep 500ms

Escape
Type "q"
Sleep 500ms
