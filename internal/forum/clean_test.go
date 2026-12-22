package forum

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestCleanLines(t *testing.T) {
	doc, err := html.Parse(strings.NewReader("<div>un<br />\ndeux<br />\n<br />\ntrois</div>"))
	if err != nil {
		t.Fatal(err)
	}
	if _, plain := clean(doc); plain != "un\ndeux\n\ntrois" {
		t.Errorf("plain = %q", plain)
	}
}
