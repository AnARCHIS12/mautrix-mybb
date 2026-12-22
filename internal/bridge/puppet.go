package bridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/forum"
)

// bridged marks what the bridge writes under a person's own account: it comes back to the
// bridge like anything they type, and must not be sent to the forum.
const bridged = "io.github.mautrix_mybb.bridged"

// marked is a message carrying that mark.
func marked(msg *event.MessageEventContent) *event.Content {
	return &event.Content{Parsed: msg, Raw: map[string]any{bridged: true}}
}

// puppet writes as the person themself. It is nil without double puppeting, or for an account
// its registration does not cover.
func (p *personal) puppet(ctx context.Context, owner string) *mautrix.Client {
	if p.cfg.Matrix.DoublePuppet == "" {
		return nil
	}
	if client, known := p.puppets[owner]; known {
		return client
	}
	client := p.as.NewMautrixClient(id.UserID(owner))
	client.AccessToken = p.cfg.Matrix.DoublePuppet
	who, err := client.Whoami(ctx)
	switch {
	case err == nil && who.UserID == id.UserID(owner):
		p.puppets[owner] = client
		return client
	case errors.Is(err, mautrix.MExclusive) || errors.Is(err, mautrix.MForbidden) || errors.Is(err, mautrix.MUnknownToken):
		p.puppets[owner] = nil
	}
	p.log.Warn("cannot write under this account, using a ghost", "account", owner, "error", err)
	return nil
}

// voice is the client that shows a post in a room: a ghost, or the person themself for what
// their own forum account wrote. self is that account's number.
func (p *personal) voice(ctx context.Context, owner string, self int64, room id.RoomID, post forum.WebPost) (*mautrix.Client, bool, error) {
	if self != 0 && post.AuthorID == self {
		if client := p.puppet(ctx, owner); client != nil {
			_, err := client.JoinRoomByID(ctx, room)
			if err == nil {
				return client, true, nil
			}
			p.log.Warn("room not joined under their account, using a ghost", "room", room, "error", err)
		}
	}
	intent, err := p.author(ctx, owner, post)
	if err != nil {
		return nil, false, err
	}
	if err = p.invite(ctx, room, intent.UserID); err != nil {
		return nil, false, fmt.Errorf("invite author: %w", err)
	}
	if err = intent.EnsureJoined(ctx, room); err != nil {
		return nil, false, fmt.Errorf("join room: %w", err)
	}
	return intent.Client, false, nil
}

// claim publishes again, under the person's own account, what ghosts showed of their posts
// before double puppeting was set up. Later posts of the same thread are redone too, to keep
// their order.
func (p *personal) claim(ctx context.Context, s *forum.Session, owner string) error {
	key := "claimed:" + owner
	done, err := p.db.Value(ctx, key)
	if err != nil || done != "" {
		return err
	}
	p.mu.Lock()
	ready := p.puppet(ctx, owner) != nil
	p.mu.Unlock()
	if !ready {
		return nil
	}
	threads, err := p.db.MyThreads(ctx, owner)
	if err != nil {
		return err
	}
	ghost := p.ownGhost(owner, s.UserID(), "")
	for _, tid := range threads {
		p.mu.Lock()
		err = p.claimThread(ctx, s, owner, ghost, tid)
		p.mu.Unlock()
		if err != nil {
			return fmt.Errorf("thread %d: %w", tid, err)
		}
	}
	return p.db.SetValue(ctx, key, "done")
}

func (p *personal) claimThread(ctx context.Context, s *forum.Session, owner string, ghost id.UserID, tid int64) error {
	known, err := p.db.MyThread(ctx, owner, tid)
	if err != nil || len(known) == 0 {
		return err
	}
	room, err := p.db.MyRoom(ctx, owner, fmt.Sprintf("forum:%d", known[0].ForumID))
	if err != nil || room == "" {
		return err
	}
	from, title := -1, ""
	for i, post := range known {
		if post.FromMatrix || post.Own || post.Merged {
			continue
		}
		msg, sender, err := p.message(ctx, id.RoomID(room), id.EventID(post.EventID))
		if err != nil {
			return err
		}
		if i == 0 && msg != nil {
			title, _, _ = strings.Cut(msg.Body, "\n")
		}
		if sender == ghost {
			from = i
			break
		}
	}
	if from < 0 {
		return nil
	}
	// Nothing is taken out of the room unless it has just been read again on the forum.
	readable, err := p.readable(ctx, s, tid)
	var refused *forum.Refusal
	if errors.As(err, &refused) {
		p.log.Warn("own messages left as they are", "tid", tid, "error", err)
		return nil
	}
	if err != nil {
		return err
	}
	for _, post := range known[from:] {
		if !post.FromMatrix && !post.Merged && !readable[post.ID] {
			p.log.Info("own messages left as they are: thread too long to read again", "tid", tid)
			return nil
		}
	}
	mark, _, err := p.db.ThreadMark(ctx, owner, tid)
	if err != nil {
		return err
	}
	if err = p.db.DropThreadMark(ctx, owner, tid); err != nil {
		return err
	}
	if err = p.db.SetValue(ctx, "backfill:"+room, ""); err != nil {
		return err
	}
	for _, post := range slices.Backward(known[from:]) {
		if post.FromMatrix || post.Merged {
			continue
		}
		if err = p.discard(ctx, id.RoomID(room), post, ""); err != nil {
			return err
		}
	}
	thread := forum.WebThread{ID: tid, Title: title, Mark: mark}
	return p.carry(ctx, s, owner, known[0].ForumID, id.RoomID(room), thread, false)
}

// readable lists the posts a thread met for the first time would bring.
func (p *personal) readable(ctx context.Context, s *forum.Session, tid int64) (map[int64]bool, error) {
	page, err := s.Thread(ctx, tid, 0)
	if err != nil {
		return nil, err
	}
	posts := page.Posts
	for n := max(1, page.Number-p.cfg.Sync.HistoryPages+1); n < page.Number; n++ {
		older, err := s.Thread(ctx, tid, n)
		if err != nil {
			return nil, err
		}
		posts = append(posts, older.Posts...)
	}
	found := map[int64]bool{}
	for _, post := range posts {
		found[post.ID] = true
	}
	return found, nil
}
