package bridge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// repair removes, once, the copies that versions 0.5.3 and 0.5.4 could publish: a post shown
// twice in a row, the second time as a reply to itself, which then stood for the post.
func (p *personal) repair(ctx context.Context, owner string) error {
	key := "repaired:" + owner
	done, err := p.db.Value(ctx, key)
	if err != nil || done != "" {
		return err
	}
	threads, err := p.db.MyThreads(ctx, owner)
	if err != nil {
		return err
	}
	for _, tid := range threads {
		p.mu.Lock()
		err = p.repairThread(ctx, owner, tid)
		p.mu.Unlock()
		if err != nil {
			return fmt.Errorf("thread %d: %w", tid, err)
		}
	}
	return p.db.SetValue(ctx, key, "done")
}

func (p *personal) repairThread(ctx context.Context, owner string, tid int64) error {
	known, err := p.db.MyThread(ctx, owner, tid)
	if err != nil || len(known) == 0 || known[0].FromMatrix {
		return err
	}
	first := known[0]
	room, err := p.db.MyRoom(ctx, owner, fmt.Sprintf("forum:%d", first.ForumID))
	if err != nil || room == "" {
		return err
	}
	copied, sender, err := p.message(ctx, id.RoomID(room), id.EventID(first.EventID))
	if err != nil || copied == nil {
		return err
	}
	parent := copied.RelatesTo.GetThreadParent()
	if parent == "" {
		return nil
	}
	original, author, err := p.message(ctx, id.RoomID(room), parent)
	// Only a true copy goes: same author, and the same text under the title of the thread.
	if err != nil || original == nil || author != sender || !copyOf(original.Body, copied.Body) {
		return err
	}
	if _, err = p.as.BotIntent().RedactEvent(ctx, id.RoomID(room), id.EventID(first.EventID),
		mautrix.ReqRedact{TxnID: "mybb_copy_" + first.EventID}); err != nil {
		return fmt.Errorf("redact: %w", err)
	}
	// Files that could not hang under a copy are tried again when the thread is next read.
	for _, post := range known {
		if !post.FromMatrix {
			if err = p.db.DropFailedFiles(ctx, owner, post.ID); err != nil {
				return err
			}
		}
	}
	if err = p.db.DropThreadMark(ctx, owner, tid); err != nil {
		return err
	}
	if err = p.db.SetValue(ctx, "backfill:"+room, ""); err != nil {
		return err
	}
	first.EventID = parent.String()
	return p.db.SaveMyPost(ctx, first)
}

// copyOf tells a copy of an opening post: its text, without the title the original starts with.
// Only the beginning is compared, as very long posts are cut to fit, each at its own length.
func copyOf(original, copied string) bool {
	_, text, titled := strings.Cut(original, "\n\n")
	return titled && copied != "" && strings.HasPrefix(text, copied[:min(len(copied), 500)])
}

// message reads a message of a room, or nothing when it is gone.
func (p *personal) message(ctx context.Context, room id.RoomID, eventID id.EventID) (*event.MessageEventContent, id.UserID, error) {
	evt, err := p.as.BotIntent().GetEvent(ctx, room, eventID)
	if errors.Is(err, mautrix.MNotFound) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if err = evt.Content.ParseRaw(evt.Type); err != nil && !errors.Is(err, event.ErrContentAlreadyParsed) {
		return nil, "", nil // redacted messages have nothing left to read
	}
	msg, ok := evt.Content.Parsed.(*event.MessageEventContent)
	if !ok {
		return nil, "", nil
	}
	return msg, evt.Sender, nil
}
