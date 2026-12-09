package caps

import (
	"regexp"
	"strconv"
	"strings"
)

// MaxYearsOK is the most experience a posting may demand and still reach the
// model. 2026-12-03: the user takes anything up to 3 years and no 4+.
const MaxYearsOK = 3

var (
	yrNum = `(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|twelve|fifteen)`
	// yearsRe reads "5+ years", "at least 4 years", "minimum of five years",
	// "3-5 yrs", "4 or more years". Group 1 is the qualifier, 2 the number, 3
	// the plus or range (4 its upper end), 5 the forty characters after "years".
	yearsRe = regexp.MustCompile(`(at least|minimum(?: of)?|min\.?|over|more than)?\s*\b` + yrNum +
		`\s*(\+|plus|(?:-|–|—|to)\s*` + yrNum + `\s*\+?|or more)?\s*(?:years?|yrs?)\b([^.\n]{0,40})`)
	experienceRe = regexp.MustCompile(`experience|\bexp\b`)
	// notDemand ends the phrase in something other than experience asked of
	// the candidate: a degree's length, an age, the company's history.
	notDemand = regexp.MustCompile(`^\s*(old|ago|of age|degree|course|programme|program|history|in business|anniversary)|residen|place to work`)
	wordNum   = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6,
		"seven": 7, "eight": 8, "nine": 9, "ten": 10, "twelve": 12, "fifteen": 15}
)

func atoiWord(s string) int {
	if n, ok := wordNum[s]; ok {
		return n
	}
	n, _ := strconv.Atoi(s)
	return n
}

// MinYearsDemanded is the smallest experience requirement the posting states,
// and the phrase it read it from; 0 when it states none.
//
// The smallest, so "5+ years, or 3+ with a degree" asks for 3: a regex that
// guesses wrong should keep a posting, not drop it. A bare "N years" counts only
// next to "experience" or with a qualifier ("at least", "+", a range), so "we
// have been around for 20 years" is not a demand; past 12 it is read as the
// company bragging ("over 15 years of experience supporting candidates"), and
// the model's seniority cap handles a real 15+ demand anyway.
// ponytail: English only, no context past one sentence. The 4B extract still
// reads years after the model call for the seniority cap.
func MinYearsDemanded(jd string) (int, string) {
	t := strings.ToLower(jd)
	best, quote := 0, ""
	for _, m := range yearsRe.FindAllStringSubmatchIndex(t, -1) {
		g := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return t[m[2*i]:m[2*i+1]]
		}
		n := atoiWord(g(2))
		tail := g(5)
		if n == 0 || n > 12 || notDemand.MatchString(tail) {
			continue
		}
		before := t[max(0, m[0]-30):m[0]]
		if g(1) == "" && g(3) == "" && !experienceRe.MatchString(tail) && !experienceRe.MatchString(before) {
			continue
		}
		if best == 0 || n < best {
			best, quote = n, strings.Join(strings.Fields(t[m[0]:m[1]]), " ")
		}
	}
	return best, quote
}
