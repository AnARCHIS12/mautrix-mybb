package bridge

import (
	"testing"

	"maunium.net/go/mautrix/event"
)

func TestNothingLikeALoginReachesTheForum(t *testing.T) {
	message := func(body string) *event.MessageEventContent { return &event.MessageEventContent{Body: body} }
	reply := message("> <@a:x> salut\n\n!mybb login a b")
	reply.RelatesTo = &event.RelatesTo{InReplyTo: &event.InReplyTo{EventID: "$a"}}
	edit := message("* !mybb login a b")
	edit.NewContent = message("!mybb login a b")
	for _, msg := range []*event.MessageEventContent{
		message("!mybb login a b"), message("!MyBB Login a b"), message("!mybb\nlogin a b"),
		message("!mybb\u00a0login a b"), message("x !mybb\u3000login a b"), message("!my\u200bbb login a b"),
		message("!mybb\u200blogin a b"), message("!mybb login\u200ba b"), message("x !mybb login\u200ba b"),
		message("voici : !mybb login a b"), message("!mybb help"), reply, edit,
	} {
		if !isCommand(msg) {
			t.Errorf("%q not treated as a command", msg.Body)
		}
	}
	for _, body := range []string{"bonjour", "!topic x\ny", "mybb login"} {
		if isCommand(message(body)) {
			t.Errorf("%q treated as a command", body)
		}
	}
}
