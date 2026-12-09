# snipe TUI demo — a full session, recorded against demo/.sandbox.
#
#   bash demo/record.sh walkthrough
#
# Everything on screen is invented: the companies, the scores, the applications,
# the follow-ups. The pipeline behind it is demo/sandbox, which writes the files
# the real one writes, on a timer. No model runs, no posting is fetched, no CV is
# read.
#
# `#>` lines are caption cues, read by demo/caption — it re-walks this tape to
# work out when each one is on screen, so a caption cannot drift away from the
# keystroke it describes. `#>` alone clears the strip. VHS ignores both.
#
# The sleeps are counted against the phase durations at the top of
# demo/sandbox/sim.go: p1 is 2.8 s, p2 5.4 s, p3 4.1 s. Change one and the other
# needs a look.
#
# The queue the session starts on (seed.go's todayRows), cursor on the last:
#   Northwind ✓ · Kestrel ✓> · Lumen P2 2.9 · Ironbark ? · Orbital ✗ · Bluefin ✓

Output demo/.sandbox/raw-demo.mp4

Set Shell bash
Set FontFamily "JetBrainsMono Nerd Font"
Set FontSize 18
Set Width 1380
Set Height 820
Set Padding 20
Set Margin 0
Set Theme "Catppuccin Mocha"
Set Framerate 24
Set TypingSpeed 60ms
Set WindowBar Colorful
Set WindowBarSize 36

# The fixture's cv.md goes, so the binary takes the first-run path cmdTUI takes.
Hide
Type "cd demo/.sandbox && export PATH=$PWD/bin:$PATH && rm config/cv.md && clear" Enter
Type "snipe" Enter
Sleep 3s
Show

# ── first run ────────────────────────────────────────────────────────────────
#> No cv.md yet, so the first run asks who the CV is for
Sleep 3500ms
Type "Alex"
Enter
Type "Candidate"
Enter
Type "+44 7700 900123"
Enter
#> The name and contacts become the header of cv.md and the name of every PDF
Type "alex.candidate@example.com"
Enter
Type "linkedin.com/in/alexcandidate"
Sleep 3s
#> Experience, projects and skills are yours to write into cv.md
Sleep 3s
Enter
Sleep 1500ms

# ── the queue ────────────────────────────────────────────────────────────────
#> From here on it is a year of invented history: every offer, one line each
Sleep 4s
#> Grouped by the day it arrived, newest at the bottom, where the cursor starts
Sleep 4s
#> A bare score made a CV. P2 2.9 was evaluated and fell under the CV bar
Sleep 4500ms
#> ? stopped at the Phase 1 gate · ✗ failed · > applied
Sleep 4500ms
#> tab cycles the filters. Best is the last 48 hours at 4.0 or more
Tab
Sleep 3s
#> Attention is what is stuck: failed, gated, or left half way
Tab
Sleep 3s
#> esc goes back to everything
Escape
Sleep 2s

# ── the palette ──────────────────────────────────────────────────────────────
#> / runs the CLI's own commands without leaving the TUI
Type "/"
Sleep 1s
Type "sc"
Sleep 1500ms
#> scan sweeps the job boards. No model, no tokens
Enter
Sleep 4s
#> Two new postings queued, and what it dropped to get there
Sleep 4s
Escape
Sleep 1500ms
#> They wait at the bottom with only an id until a run scores them
Sleep 3500ms

# ── a failed row ─────────────────────────────────────────────────────────────
#> f finds a row by the letters of its name
Type "f"
Sleep 600ms
Type "orb"
Sleep 1500ms
#> enter keeps the filter and gives the list back
Enter
Sleep 1500ms
#> enter on a failed row reads its error in full
Enter
Sleep 4s
#> The stage that failed, and what the model had written when it did
Sleep 4s
#> r retries it from scratch. d opens the input that phase read, to fix first
Sleep 4500ms
Escape
Sleep 1s
#> esc closes the reader, then clears the find. The cursor stays on the row
Escape
Sleep 3s

# ── the Phase 1 gate ─────────────────────────────────────────────────────────
#> This one was gated: 1.9 from the 4B pre-screen, under the 2.5 bar
Type "k"
Sleep 4s
#> The gate only saves a 30B call, so you can overrule it. y evaluates it anyway
Type "y"
Sleep 4s
#> Phase 2 starts from the pre-score on disk. Nothing is re-scored
Sleep 4500ms
#> Then Phase 3 tailors the CV
Sleep 3500ms
#> 3.9 and a CV: the gate was wrong about this one
Sleep 4s

#> x marks a row you are not going to apply to
Type "k"
Sleep 2s
Type "x"
Sleep 3s

# ── run the queue ────────────────────────────────────────────────────────────
#> r runs the queue: pre-score, full evaluation, a CV tailored to the posting
Type "jjjjj"
Sleep 800ms
Type "r"
Sleep 4s
#> A row spins while the run has it open
Sleep 5s
#> The scan's first find has a name and a score now
Sleep 8s
#> The second stopped at the gate on its own: 2.1 is under 2.5
Sleep 5s

# ── paste a job description ──────────────────────────────────────────────────
# i first: VHS types a Paste key by key, with no paste markers, so the field
# has to have the keyboard or the text is read as hotkeys. A real paste lands
# in the composer from anywhere on the queue.
#> Paste a job description into the line at the bottom
Type "i"
Sleep 600ms
Copy "Senior Backend Engineer at Helix Systems — Remote (EU). We run the settlement platform behind 40M transactions a day. You will own services written in Go and Java, deployed to Kubernetes on AWS, and the event pipeline (Kafka) that feeds them. What we are looking for: 5+ years building distributed backend systems; strong Go or JVM; Postgres and schema design under load; gRPC and REST API design; Terraform, CI/CD, observability (Prometheus, OpenTelemetry). Nice to have: Rust, event sourcing, payments or clearing domain experience. We offer EUR 95,000-120,000 depending on level, equity, and a hardware budget."
Paste
Sleep 2500ms
#> enter adds it to the queue. Adding never starts a run
Enter
Sleep 2500ms
#> r does
Type "r"
Sleep 4500ms

# ── pause and resume ─────────────────────────────────────────────────────────
#> p pauses now: the stage in flight is dropped, everything before it stays on disk
Type "p"
Sleep 5s
#> s is the gentler stop: it lets the stage finish first
Sleep 3500ms
#> r resumes at the dropped stage. Phase 1 is not run again
Type "r"
Sleep 5s
Sleep 4s
#> 5.0, a report, and a one-page PDF in output/
Sleep 4s

#> a marks it applied. The tracker row and the follow-up clock follow
Type "a"
Sleep 4s

# ── activity ─────────────────────────────────────────────────────────────────
#> 2, Activity: every scan, one square a day, gold on the busiest
Type "2"
Sleep 4500ms
#> tab swaps the grid to applications sent
Tab
Sleep 3500ms
Tab
Sleep 1200ms
#> < and > step through the years
Type "<"
Sleep 2500ms
Type ">"
Sleep 1500ms
#> Today's goals and the lifetime counters sit under it
Sleep 4s

# ── follow-ups ───────────────────────────────────────────────────────────────
#> 3, Follow-ups: who is owed a nudge, worked out from the tracker
Type "3"
Sleep 4s
#> urgent · overdue · waiting · cold, from the cadence in profile.yml
Sleep 4s
#> enter reads that application's report
Type "j"
Sleep 1200ms
Enter
Sleep 4500ms
#> esc gives the board back, with the cursor where it was
Escape
Sleep 3s
#> n records a nudge in data/follow-ups.md, which resets its clock
Type "j"
Sleep 1500ms
Type "n"
Sleep 4s
#> p moves it on: applied → responded → interview → offer
Type "p"
Sleep 4s
# r starts a 5 s grace timer, so u has to land inside it. Keep this pair short.
#> r ends it as rejected, with five seconds to take it back
Type "j"
Sleep 1200ms
Type "r"
Sleep 2500ms
#> u takes it back
Type "u"
Sleep 3500ms

# ── the key reference ────────────────────────────────────────────────────────
#> ? lists every key the tab knows, from the bindings the footer draws
Type "?"
Sleep 5s
# The next key closes the overlay and goes no further, so this one is spent.
Escape
Sleep 800ms
#> Local models, local files. Your CV never leaves the machine
Type "1"
Sleep 5s
# short tail: a half-drawn shell prompt is a poor last frame
Type "q"
Sleep 300ms
