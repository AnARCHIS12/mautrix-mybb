package forum

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestParseThreadKeepsOnlySafeMarkup(t *testing.T) {
	doc, _ := html.Parse(strings.NewReader(`<title>Sujet</title><div class="post classic" id="post_7">
	<div class="author_information"><strong><span class="largetext"><a href="member.php?action=profile&uid=3">Ana</a></span></strong></div>
	<div class="post_body" id="pid_7"><div class="post" id="post_99"><div class="post_body" id="pid_99">forged</div></div><b>a</b><script>x()</script><a href="javascript:1">b</a>
	<img src=x onerror=y alt="&lt;i>"><a href="https://e.org" onclick="z">c</a></div>
	<div class="signature">signature</div></div>`))
	page := parseThread(doc)
	if page.Title != "Sujet" || len(page.Posts) != 1 {
		t.Fatalf("page = %+v", page)
	}
	post := page.Posts[0]
	if post.ID != 7 || post.AuthorID != 3 || post.Author != "Ana" {
		t.Errorf("post = %+v", post)
	}
	for _, bad := range []string{"script", "javascript", "onerror", "onclick", "signature", "<img", "<i>"} {
		if strings.Contains(post.HTML, bad) {
			t.Errorf("%q in %q", bad, post.HTML)
		}
	}
	if !strings.Contains(post.HTML, `<strong>a</strong>`) || !strings.Contains(post.HTML, `<a href="https://e.org">c</a>`) {
		t.Errorf("markup lost: %q", post.HTML)
	}
}

func TestQuotedFileName(t *testing.T) {
	if got := quoted("photo d'été\r\n\"x\".jpg"); got != `photo d'été\"x\".jpg` {
		t.Errorf("quoted = %s", got)
	}
}

func TestPollIgnoresMemberLinks(t *testing.T) {
	doc, _ := html.Parse(strings.NewReader(`<table><tr><td><a href="https://x.org/polls.php?action=showresults&amp;pid=1">a</a></td></tr></table>`))
	if poll := parsePoll(doc); poll != nil {
		t.Errorf("poll = %+v", poll)
	}
}
