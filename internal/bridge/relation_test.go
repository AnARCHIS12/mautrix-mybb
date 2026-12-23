package bridge

import (
	"context"
	"testing"
)

func TestUnder(t *testing.T) {
	threaded := under("$root", false)
	if threaded.GetThreadParent() != "$root" {
		t.Fatalf("threaded: parent %q", threaded.GetThreadParent())
	}
	flat := under("$root", true)
	if flat.GetThreadParent() != "" || flat.GetNonFallbackReplyTo() != "$root" {
		t.Fatalf("flat: thread %q, reply %q", flat.GetThreadParent(), flat.GetNonFallbackReplyTo())
	}
}

// With flat replies a forgotten "reply" must not publish a new topic on the forum.
func TestUnasked(t *testing.T) {
	for _, c := range []struct {
		body       string
		flat, want bool
	}{
		{"Bonjour", false, false},
		{"Bonjour", true, true},
		{"photo.jpg", true, true},
		{"!topic Titre\nTexte", true, false},
		{"!topicale", true, true},
	} {
		if got := unasked(c.body, c.flat); got != c.want {
			t.Errorf("unasked(%q, %v) = %v", c.body, c.flat, got)
		}
	}
}

// A command on its own answers nothing: no empty event may be looked up in the database.
func TestAnsweredNothing(t *testing.T) {
	post, err := (&personal{}).answered(context.Background(), "@a:example.org", "")
	if post != nil || err != nil {
		t.Fatalf("answered nothing = %+v, %v", post, err)
	}
}
