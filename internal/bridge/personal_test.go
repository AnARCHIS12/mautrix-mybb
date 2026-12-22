package bridge

import (
	"encoding/json"
	"strings"
	"testing"

	"mautrix-mybb/internal/store"

	"mautrix-mybb/internal/forum"
)

func TestWebContentBoundsTheEncodedSize(t *testing.T) {
	long := strings.Repeat("<\x01", maxContent)
	for _, title := range []string{"", long} {
		msg := webContent(forum.WebPost{Text: long, HTML: long}, title)
		encoded, err := json.Marshal(msg)
		if err != nil || len(encoded) > maxContent {
			t.Errorf("encoded %d bytes, err %v", len(encoded), err)
		}
	}
}

func TestTopic(t *testing.T) {
	for in, want := range map[string][3]string{
		"Bonjour à tous":         {"Bonjour à tous", "Bonjour à tous", "ok"},
		"Titre\nLe texte\nsuite": {"Titre", "Le texte\nsuite", "ok"},
		"!topic Titre\nTexte":    {"Titre", "Texte", "ok"},
		"!topic":                 {"", "", ""},
		"!vot 2":                 {"", "", ""},
	} {
		subject, message, ok := topic(in)
		if subject != want[0] || message != want[1] || ok != (want[2] == "ok") {
			t.Errorf("topic(%q) = %q, %q, %v", in, subject, message, ok)
		}
	}
	long := strings.Repeat("é", 100)
	if subject, message, _ := topic(long); len([]rune(subject)) != maxSubject || message != long {
		t.Errorf("long subject = %d runes", len([]rune(subject)))
	}
}

func TestBang(t *testing.T) {
	for in, want := range map[string]bool{"!pm bob | x": true, "  !Delete": true, "!!!": false, "! non": false, "bonjour !": false} {
		if bang(in) != want {
			t.Errorf("bang(%q) = %v", in, !want)
		}
	}
}

func TestUnique(t *testing.T) {
	got := unique([]forum.WebPost{{ID: 3}, {ID: 1}, {ID: 3}, {ID: 1}, {ID: 2}})
	if len(got) != 3 || got[0].ID != 1 || got[2].ID != 3 {
		t.Errorf("unique = %+v", got)
	}
}

func TestCopyOf(t *testing.T) {
	for _, c := range []struct {
		original, copied string
		want             bool
	}{
		{"Titre\n\nLe texte", "Le texte", true},
		{"Titre\n\nLe texte", "Une réponse", false},
		{"Titre\n\nLe texte", "", false},
		{"Sans titre", "Sans titre", false},
	} {
		if got := copyOf(c.original, c.copied); got != c.want {
			t.Errorf("copyOf(%q, %q) = %t", c.original, c.copied, got)
		}
	}
}

func TestSplice(t *testing.T) {
	post := "un\r\n[hr]\r\ndeux\r\n[hr]\r\ntrois"
	for _, c := range []struct {
		said, body, want string
		ok               bool
	}{
		{"deux", "2", "un\n[hr]\n2\n[hr]\ntrois", true},
		{"un", "", "deux\n[hr]\ntrois", true},
		{"autre", "x", "", false},
		{"", "x", "", false},
	} {
		if got, ok := splice(post, c.said, c.body); got != c.want || ok != c.ok {
			t.Errorf("splice(%q, %q) = %q, %t", c.said, c.body, got, ok)
		}
	}
}

func TestWhole(t *testing.T) {
	sent, own, joined := &store.MyPost{FromMatrix: true}, &store.MyPost{Own: true}, &store.MyPost{FromMatrix: true, Merged: true}
	for name, c := range map[string]struct {
		post                *store.MyPost
		form, said          string
		unchanged, deleting bool
		want                bool
	}{
		"same text":                        {own, "a\r\nb", "a\nb", false, false, true},
		"edit of formatted own post":       {own, "[b]a[/b]", "a", true, false, false},
		"delete of formatted own post":     {own, "[b]a[/b]", "a", true, true, true},
		"delete after text added":          {own, "a\nmore", "a", false, true, false},
		"delete of joined own post":        {own, "a\n[hr]\nb", "a b", true, true, false},
		"sent, changed on the forum":       {sent, "a\n[hr]\nf", "a", false, false, false},
		"sent before texts were noted":     {sent, "a", "", true, false, true},
		"joined, first message":            {joined, "a\n[hr]\nb", "a", true, false, false},
		"joined, other messages now gone":  {joined, "b", "b", true, true, true},
		"joined, never whole without text": {joined, "a\n[hr]\nb", "", true, true, false},
	} {
		if got := whole(c.post, c.form, c.said, c.unchanged, c.deleting); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}
