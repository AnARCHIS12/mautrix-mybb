package bridge

import "testing"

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
