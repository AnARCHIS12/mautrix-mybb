package format

import (
	"strings"
	"testing"
)

func TestHTMLNeverLetsForumContentInject(t *testing.T) {
	for _, input := range []string{
		`<script>alert(1)</script>`,
		`[url=javascript:alert(1)]x[/url]`,
		`[url=https://a" onmouseover="x]y[/url]`,
		`[img]data:text/html,<b>[/img]`,
		`[url=http://a[img=]t[/url][img]http://e/ onmouseover=x[/img]`,
		`[quote='<img src=x>']a[/quote]`,
		`[code]</code></pre><script>[/code]`,
	} {
		got := HTML(input)
		for _, bad := range []string{"<script", "href=\"javascript", "href=\"data", "<img", `" onmouseover="`, ` onmouseover=x">`, `<a href="http://a<`} {
			if strings.Contains(got, bad) {
				t.Errorf("HTML(%q) = %q contains %q", input, got, bad)
			}
		}
	}
}

func TestHTMLAndPlain(t *testing.T) {
	got := HTML("[b]gras[/b] [url=https://example.org]lien[/url]\r\n[quote='Ana' pid='3' dateline='1']salut[/quote][i]seul")
	want := `<strong>gras</strong> <a href="https://example.org">lien</a><br><blockquote><strong>Ana</strong><br>salut</blockquote>[i]seul`
	if got != want {
		t.Errorf("HTML = %q, want %q", got, want)
	}
	if got := Plain("[b]a[/b] [1]"); got != "a [1]" {
		t.Errorf("Plain = %q", got)
	}
	if got := FromMatrix("> <@a:b> x\n\nréponse", true); got != "réponse" {
		t.Errorf("FromMatrix = %q", got)
	}
	if got := Name("a[/b]\n[img]"); got != "a/bimg" {
		t.Errorf("Name = %q", got)
	}
}
