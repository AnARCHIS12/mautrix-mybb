package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/format"
	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

const (
	watermarkKey = "watermark"
	// maxContent leaves room under the 64 KiB event limit, an edit carrying the text twice.
	maxContent = 28000
)

// poll carries what happened on the forum over to Matrix. Most rounds only look at new
// posts; a full round also finds edits and removals.
func (b *Bridge) poll(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if closed, err := b.reader.Closed(ctx); err != nil || closed {
		return err
	}
	forums, err := b.reader.Forums(ctx)
	if err != nil {
		return err
	}
	rooms, err := b.syncStructure(ctx, forums)
	if err != nil {
		return err
	}
	mark, err := b.db.Value(ctx, watermarkKey)
	if err != nil {
		return err
	}
	since, _ := strconv.ParseInt(mark, 10, 64) // empty on the very first round
	full := time.Since(b.lastFull) >= b.cfg.Sync.FullInterval
	if full {
		since = 0
	}
	index, err := b.reader.Index(ctx, since)
	if err != nil {
		return fmt.Errorf("list posts: %w", err)
	}
	known, err := b.db.Posts(ctx)
	if err != nil {
		return err
	}
	if full {
		if err = b.removeGone(ctx, index, known, rooms); err != nil {
			return err
		}
		b.lastFull = time.Now()
	}
	skip := mark == "" && !b.cfg.Sync.InitialImport
	return b.apply(ctx, index, known, rooms, skip)
}

func (b *Bridge) apply(ctx context.Context, index []forum.PostRef, known map[int64]store.Post, rooms map[int64]store.Room, skip bool) error {
	var highest int64
	for _, ref := range index {
		if _, visible := rooms[ref.ForumID]; !visible {
			continue
		}
		highest = max(highest, ref.ID)
		old, seen := known[ref.ID]
		var err error
		if seen && old.Held { // approved: it is already in Matrix, from its author
			old.Held, old.Hash = false, ref.Hash
			if err = b.db.SavePost(ctx, old); err != nil {
				return err
			}
			continue
		}
		switch {
		case skip:
			err = b.db.SavePost(ctx, store.Post{ID: ref.ID, ThreadID: ref.ThreadID, ForumID: ref.ForumID,
				Origin: store.Skipped, Hash: ref.Hash})
		case !seen:
			err = b.publish(ctx, ref.ID, rooms)
		case old.Origin == store.FromForum && old.Hash != ref.Hash:
			err = b.republishEdit(ctx, old)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil { // one bad post must not stop the others; a full round retries it
			b.log.Error("post not carried", "pid", ref.ID, "error", err)
		}
	}
	mark, err := b.db.Value(ctx, watermarkKey)
	if err != nil {
		return err
	}
	previous, _ := strconv.ParseInt(mark, 10, 64)
	return b.db.SetValue(ctx, watermarkKey, strconv.FormatInt(max(previous, highest), 10))
}

// removeGone redacts posts that were deleted, hidden, moved or became private.
func (b *Bridge) removeGone(ctx context.Context, index []forum.PostRef, known map[int64]store.Post, rooms map[int64]store.Room) error {
	current := make(map[int64]forum.PostRef, len(index))
	for _, ref := range index {
		if _, visible := rooms[ref.ForumID]; visible {
			current[ref.ID] = ref
		}
	}
	for pid, post := range known {
		ref, present := current[pid]
		if present && ref.ForumID == post.ForumID && ref.ThreadID == post.ThreadID {
			continue
		}
		if post.Held {
			visible, exists, err := b.reader.Visibility(ctx, pid)
			if err != nil {
				return err
			}
			if exists && visible == 0 {
				continue
			}
		}
		if err := b.remove(ctx, post); err != nil {
			b.log.Error("post not removed", "pid", pid, "error", err)
			continue
		}
		delete(known, pid)
	}
	return nil
}

// remove redacts a post with every replacement of it, then forgets it.
func (b *Bridge) remove(ctx context.Context, post store.Post) error {
	for _, event := range append(strings.Fields(post.Edits), post.EventID) {
		if event == "" {
			continue
		}
		_, err := b.as.BotIntent().RedactEvent(ctx, id.RoomID(post.RoomID), id.EventID(event),
			mautrix.ReqRedact{TxnID: "mybb_gone_" + event})
		if err != nil {
			return fmt.Errorf("redact: %w", err)
		}
	}
	// A restored post must not reuse the transaction of the redacted event.
	if err := b.db.SetValue(ctx, generationKey(post.ID), strconv.FormatInt(time.Now().UnixNano(), 36)); err != nil {
		return err
	}
	return b.db.DeletePost(ctx, post.ID)
}

func generationKey(pid int64) string { return fmt.Sprintf("generation:%d", pid) }

func content(post *forum.Post) *event.MessageEventContent {
	message := post.Message
	for {
		msg := render(post, message)
		encoded, err := json.Marshal(msg)
		runes := []rune(message)
		if (err == nil && len(encoded) <= maxContent) || len(runes) < 100 {
			return msg
		}
		message = string(runes[:len(runes)*3/4]) + " […]"
	}
}

func render(post *forum.Post, message string) *event.MessageEventContent {
	body, html := format.Plain(message), format.HTML(message)
	if post.First {
		body = post.Subject + "\n\n" + body
		html = "<h4>" + format.HTML(post.Subject) + "</h4>" + html
	}
	return &event.MessageEventContent{MsgType: event.MsgText, Body: body,
		Format: event.FormatHTML, FormattedBody: html}
}

// publish sends one forum post, opening its thread first if Matrix does not have it yet.
func (b *Bridge) publish(ctx context.Context, pid int64, rooms map[int64]store.Room) error {
	post, err := b.reader.Post(ctx, pid)
	if err != nil || post == nil {
		return err
	}
	room, visible := rooms[post.ForumID]
	if !visible {
		return nil
	}
	if done, err := b.db.ThreadRoot(ctx, post.ThreadID); err != nil || (post.First && done != nil && done.ID == pid) {
		return err
	}
	msg := content(post)
	if !post.First {
		root, err := b.root(ctx, post.ThreadID, rooms)
		if err != nil {
			return err
		}
		if root != "" {
			msg.RelatesTo = (&event.RelatesTo{}).SetThread(root, root)
		}
	}
	intent, err := b.ghost(ctx, post.AuthorID, post.Author)
	if err != nil {
		return err
	}
	roomID := id.RoomID(room.ID)
	if err = intent.EnsureJoined(ctx, roomID); err != nil {
		return fmt.Errorf("join room: %w", err)
	}
	generation, err := b.db.Value(ctx, generationKey(post.ID))
	if err != nil {
		return err
	}
	// The transaction identifier makes a retry after a crash harmless.
	sent, err := intent.SendMessageEvent(ctx, roomID, event.EventMessage, msg, mautrix.ReqSendEvent{
		Timestamp: post.Timestamp * 1000, TransactionID: fmt.Sprintf("mybb_%d_%s_%s", post.ID, post.Hash, generation)})
	if err != nil {
		return fmt.Errorf("send: %w", err)
	}
	return b.db.SavePost(ctx, store.Post{ID: post.ID, ThreadID: post.ThreadID, ForumID: post.ForumID,
		RoomID: room.ID, EventID: sent.EventID.String(), Origin: store.FromForum,
		Sender: intent.UserID.String(), Hash: post.Hash, First: post.First})
}

// root returns the event of a thread's opening post, publishing it if needed.
func (b *Bridge) root(ctx context.Context, tid int64, rooms map[int64]store.Room) (id.EventID, error) {
	root, err := b.db.ThreadRoot(ctx, tid)
	if err != nil || root != nil {
		if root == nil {
			return "", err
		}
		return id.EventID(root.EventID), nil
	}
	first, err := b.reader.FirstPost(ctx, tid)
	if err != nil || first == nil {
		return "", err
	}
	if err = b.publish(ctx, first.ID, rooms); err != nil {
		return "", err
	}
	if root, err = b.db.ThreadRoot(ctx, tid); err != nil || root == nil {
		return "", err
	}
	return id.EventID(root.EventID), nil
}

func (b *Bridge) republishEdit(ctx context.Context, old store.Post) error {
	post, err := b.reader.Post(ctx, old.ID)
	if err != nil || post == nil {
		return err
	}
	intent, err := b.ghost(ctx, post.AuthorID, post.Author)
	if err != nil {
		return err
	}
	// Only the sender of an event may replace it.
	if intent.UserID.String() == old.Sender {
		msg := content(post)
		msg.SetEdit(id.EventID(old.EventID))
		sent, err := intent.SendMessageEvent(ctx, id.RoomID(old.RoomID), event.EventMessage, msg,
			mautrix.ReqSendEvent{TransactionID: fmt.Sprintf("mybb_edit_%d_%s", post.ID, post.Hash)})
		if err != nil {
			return fmt.Errorf("send edit: %w", err)
		}
		old.Edits = strings.TrimSpace(old.Edits + " " + sent.EventID.String())
	}
	old.Hash = post.Hash
	return b.db.SavePost(ctx, old)
}
