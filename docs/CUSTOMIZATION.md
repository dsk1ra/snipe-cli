# Customization Guide

## Profile (config/profile.yml)

This is the single source of truth for your identity. All modes read from here.

Key sections:
- **candidate**: Name, email, phone, location, LinkedIn, portfolio
- **target_roles**: Your North Star roles and archetypes
- **narrative**: Your headline, exit story, superpowers, proof points
- **compensation**: Target range, minimum, currency
- **location**: Country, timezone, visa status, on-site availability

## Target Roles (config/profile.md)

The archetype table in `config/profile.md` determines how offers are scored and CVs are framed. Edit the table to match YOUR career targets:

```markdown
| Archetype | Thematic axes | What they buy |
|-----------|---------------|---------------|
| **Your Role 1** | key skills | what they need |
| **Your Role 2** | key skills | what they need |
```

Also update the "Adaptive Framing" table to map YOUR specific projects to each archetype.

## Portals (config/portals.yml)

Copy from `config/portals.example.yml` and customize:

1. **title_filter.positive**: Keywords matching your target roles
2. **title_filter.negative**: Tech stacks or domains to exclude
3. **search_queries**: WebSearch queries for job boards (Ashby, Greenhouse, Lever)
4. **tracked_companies**: Companies to check directly

## CV Template (templates/cv-template.tex)

[Jake's Resume](https://github.com/jakegut/resume), compiled by `pdflatex`:
- **Font**: Latin Modern (the LaTeX default) -- no font files to manage
- **Layout**: Single-column, A4, 0.45in margins, ruled small-caps headings
- **Sections**: Technical Skills, Work Experience, Projects, Education

To customize spacing or section order, edit `templates/cv-template.tex` directly.
Requires TeX Live (`titlesec`, `enumitem`, `tabularx`, `marvosym`, `fancyhdr`,
`glyphtounicode`). Colours are deliberate: there are none, because the palette
was the least ATS-safe thing in the old template.


## States

The canonical states and their aliases are the constants and the `aliases` map
at the top of `internal/store/tracker/tracker.go`. `snipe tracker fix` rewrites any
alias in `data/applications.md` to its canonical state.
