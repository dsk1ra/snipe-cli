package web

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const duckPage = `<div class="result"><h2><a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Facme.example%2Fabout%3Fa%3D1&amp;rut=x">Acme &amp; Sons</a></h2>
<a class="result__snippet" href="x">Acme makes <b>rota</b> software.</a></div>
<div class="result--ad"><a rel="nofollow" class="result__a" href="https://duckduckgo.com/y.js?ad_domain=x">Buy now</a></div>
<div class="result"><a rel="nofollow" class="result__a" href="https://blog.acme.example/">Blog</a></div>`

const bingPage = `<?xml version="1.0"?><rss><channel><item><title>Acme</title><link>https://acme.example/</link><description>Rota &lt;b&gt;software&lt;/b&gt;</description></item></channel></rss>`

func TestSearch(t *testing.T) {
	rs := parseDuck(duckPage)
	if len(rs) != 2 || rs[0] != (Result{"Acme & Sons", "https://acme.example/about?a=1", "Acme makes rota software."}) {
		t.Fatalf("parseDuck: %+v", rs)
	}
	if rs[1].Snippet != "" {
		t.Errorf("the second result took another's snippet: %q", rs[1].Snippet)
	}

	// A DuckDuckGo page with no results on it is a refusal, so Bing is asked.
	c := &Client{Get: func(_ context.Context, target string) (string, string, error) {
		if strings.Contains(target, "duckduckgo") {
			return target, "<html>are you a robot</html>", nil
		}
		return target, bingPage, nil
	}}
	if rs, err := c.Search(context.Background(), "acme rota"); err != nil || len(rs) != 1 || rs[0].Snippet != "Rota software" {
		t.Errorf("fallback: %+v, %v", rs, err)
	}
	down := &Client{Get: func(context.Context, string) (string, string, error) { return "", "", errors.New("down") }}
	if _, err := down.Search(context.Background(), "acme"); err == nil {
		t.Error("both engines down is not an error")
	}
}

func TestRead(t *testing.T) {
	page := `<!doctype html><html><head><title>About | Acme</title><meta name="description" content="Acme makes rota software for care homes."></head>
<body><nav><a>Home of the menu that nobody needs to read</a></nav><script>var a = "not a sentence anybody wrote for people"</script>
<p>Short line.</p><p>Managers in 400 homes open it before the <b>six o'clock</b> handover.</p></body></html>`
	c := &Client{Get: func(_ context.Context, target string) (string, string, error) { return target + "#final", page, nil }}
	p, err := c.Read(context.Background(), "https://acme.example/about", 4000)
	want := "Acme makes rota software for care homes.\nManagers in 400 homes open it before the six o'clock handover."
	if err != nil || p.Title != "About | Acme" || p.Text != want || !strings.HasSuffix(p.URL, "#final") {
		t.Errorf("Read: %+v, %v", p, err)
	}
	pdf := &Client{Get: func(_ context.Context, target string) (string, string, error) { return target, "%PDF-1.7", nil }}
	if _, err := pdf.Read(context.Background(), "https://acme.example/a.pdf", 4000); err == nil {
		t.Error("a PDF was read as a page")
	}
}
