package bridge

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"mautrix-mybb/internal/store"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// under ties a reply to the first message of its topic: in a thread, or, with flat, as a plain
// reply that every client shows in the room itself.
func under(root id.EventID, flat bool) *event.RelatesTo {
	if flat {
		return (&event.RelatesTo{}).SetReplyTo(root)
	}
	return (&event.RelatesTo{}).SetThread(root, root)
}

// unasked tells whether a message on its own must not open a topic: with flat replies the room
// reads like a chat, so only "!topic" says that a new one is wanted.
func unasked(body string, flat bool) bool {
	_, asked := cutCommand(body, strings.TrimSpace(topicPrefix))
	return flat && !asked
}

// answered is the post a reply is about: the one shown by that message, by a message the forum
// joined to it, or the first one of the topic whose poll was answered.
func (p *personal) answered(ctx context.Context, owner string, event id.EventID) (*store.MyPost, error) {
	if event == "" {
		return nil, nil
	}
	post, err := p.postByEvent(ctx, owner, event)
	if err != nil || post != nil {
		return post, err
	}
	pid, _, err := p.db.Part(ctx, owner, event.String())
	if err != nil || pid != 0 {
		if err != nil {
			return nil, err
		}
		return p.db.MyPost(ctx, owner, pid)
	}
	value, err := p.db.Value(ctx, pollKey(owner, event))
	if err != nil || value == "" {
		return nil, err
	}
	tid, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("poll topic: %w", err)
	}
	known, err := p.db.MyThread(ctx, owner, tid)
	if err != nil || len(known) == 0 {
		return nil, err
	}
	return &known[0], nil
}

func pollKey(owner string, event id.EventID) string {
	return "pollevent:" + owner + "|" + event.String()
}
