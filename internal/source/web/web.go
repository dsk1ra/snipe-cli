// Package web is the internet access a cover letter's research gets: a keyless
// search and a reader that turns a page into plain sentences.
//
// Everything goes through registry.Web, whose dialer refuses private and
// loopback addresses. That matters here: a posting, a search result and a
// redirect are all somebody else's text, and any of them can name a host on
// this machine's network.
//
// Only the query leaves the machine. Callers build it from the posting and the
// company's name, never from the CV.
package web

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/dsk1ra/snipe-cli/internal/source/registry"
)

// Result is one search hit.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// Client searches and reads pages. Get is registry.Web's, or a test's.
type Client struct {
	Get func(ctx context.Context, target string) (finalURL, body string, err error)
}

func New() *Client { return &Client{Get: registry.NewWeb().Get} }

const (
	duckURL = "https://html.duckduckgo.com/html/?kl=uk-en&q="
	bingURL = "https://www.bing.com/search?format=rss&cc=gb&q="
)

// Search asks DuckDuckGo's HTML endpoint and falls back to Bing's RSS feed.
// Neither needs a key. DuckDuckGo answers a client it distrusts with a page
// that has no results on it, so empty is treated as a failure, not an answer.
func (c *Client) Search(ctx context.Context, query string) ([]Result, error) {
	q := url.QueryEscape(strings.TrimSpace(query))
	_, body, duckErr := c.Get(ctx, duckURL+q)
	if duckErr == nil {
		if rs := parseDuck(body); len(rs) > 0 {
			return rs, nil
		}
		duckErr = errors.New("no results")
	}
	_, body, err := c.Get(ctx, bingURL+q)
	if err != nil {
		return nil, fmt.Errorf("search %q: duckduckgo: %v; bing: %w", query, duckErr, err)
	}
	return parseBing(body)
}

var (
	duckLink    = regexp.MustCompile(`(?s)<a[^>]+class="result__a"[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	duckSnippet = regexp.MustCompile(`(?s)<a[^>]+class="result__snippet"[^>]*>(.*?)</a>`)
	tagRe       = regexp.MustCompile(`(?s)<[^>]*>`)
)

func parseDuck(body string) []Result {
	var out []Result
	links := duckLink.FindAllStringSubmatchIndex(body, -1)
	for i, m := range links {
		target := html.UnescapeString(body[m[2]:m[3]])
		if u, err := url.Parse(target); err == nil {
			if real := u.Query().Get("uddg"); real != "" {
				target = real
			}
		}
		// An advert keeps pointing at duckduckgo.com/y.js after the unwrap.
		if !strings.HasPrefix(target, "http") || strings.Contains(target, "duckduckgo.com/") {
			continue
		}
		// The snippet belongs to this result only if it sits before the next.
		end := len(body)
		if i+1 < len(links) {
			end = links[i+1][0]
		}
		r := Result{Title: plain(body[m[4]:m[5]]), URL: target}
		if s := duckSnippet.FindStringSubmatch(body[m[1]:end]); s != nil {
			r.Snippet = plain(s[1])
		}
		out = append(out, r)
	}
	return out
}

func parseBing(body string) ([]Result, error) {
	var feed struct {
		Items []struct {
			Title string `xml:"title"`
			Link  string `xml:"link"`
			Desc  string `xml:"description"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal([]byte(body), &feed); err != nil {
		return nil, fmt.Errorf("bing rss: %w", err)
	}
	var out []Result
	for _, it := range feed.Items {
		out = append(out, Result{Title: plain(it.Title), URL: it.Link, Snippet: plain(it.Desc)})
	}
	return out, nil
}

// plain is a fragment of HTML as one line of text.
func plain(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(s, ""))), " ")
}

// Page is a web page as text.
type Page struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

var (
	// Go's RE2 has no backreferences, so each container is its own pattern.
	dropRes = func() (out []*regexp.Regexp) {
		for _, t := range []string{"script", "style", "noscript", "svg", "nav", "footer", "form", "template", "iframe", "select", "button"} {
			out = append(out, regexp.MustCompile(`(?is)<`+t+`\b.*?</`+t+`\s*>`))
		}
		return append(out, regexp.MustCompile(`(?s)<!--.*?-->`))
	}()
	titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	descRe  = regexp.MustCompile(`(?is)<meta[^>]+(?:name|property)=["'](?:og:)?description["'][^>]+content=["'](.*?)["'][^>]*>`)
	blockRe = regexp.MustCompile(`(?i)<(?:/?(?:p|div|li|ul|ol|h[1-6]|section|article|header|main|aside|table|tr|td|th|blockquote|dd|dt|figcaption)\b[^>]*|br\s*/?)>`)
)

// Read fetches a page and keeps its sentences, up to limit characters.
//
// Lines of fewer than six words are menus, buttons and headings; dropping them
// is most of what a readability library would do for this use. A page that
// draws itself with JavaScript leaves only its description, which is still the
// company's own sentence about itself.
//
// ponytail: regexes, not a parser. Broken markup costs a sentence, and the
// caller checks every quote against this same text. golang.org/x/net/html if a
// page that matters ever comes out empty.
func (c *Client) Read(ctx context.Context, target string, limit int) (Page, error) {
	final, body, err := c.Get(ctx, target)
	if err != nil {
		return Page{}, err
	}
	head := strings.ToLower(body[:min(len(body), 2048)])
	if !strings.Contains(head, "<html") && !strings.Contains(head, "<!doctype") && !strings.Contains(head, "<head") {
		return Page{}, fmt.Errorf("%s: not an HTML page", target)
	}
	p := Page{URL: final}
	if m := titleRe.FindStringSubmatch(body); m != nil {
		p.Title = plain(m[1])
	}
	var lines []string
	seen := map[string]bool{}
	add := func(s string) {
		s = plain(s)
		if len(strings.Fields(s)) >= 6 && !seen[s] {
			seen[s] = true
			lines = append(lines, s)
		}
	}
	if m := descRe.FindStringSubmatch(body); m != nil {
		add(m[1])
	}
	for _, re := range dropRes {
		body = re.ReplaceAllString(body, " ")
	}
	for _, ln := range strings.Split(blockRe.ReplaceAllString(body, "\x00"), "\x00") {
		add(ln)
	}
	p.Text = strings.Join(lines, "\n")
	if len(p.Text) > limit {
		cut := strings.LastIndexByte(p.Text[:limit], ' ')
		p.Text = p.Text[:max(cut, 0)]
	}
	if p.Text == "" {
		return p, fmt.Errorf("%s: no readable text", target)
	}
	return p, nil
}
