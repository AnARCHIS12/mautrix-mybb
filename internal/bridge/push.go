package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/format"
	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

const (
	maxAttempts = 8
	// A refusal is retried a few times only, enough to outlast the anti-flood delay.
	refusedAttempts = 4
	maxMessage      = 20000
	topicPrefix     = "!topic "
)

// queued is the part of a Matrix event the forum side needs.
type queued struct {
	ID      id.EventID                 `json:"id"`
	Room    id.RoomID                  `json:"room"`
	Sender  id.UserID                  `json:"sender"`
	Redacts id.EventID                 `json:"redacts,omitempty"`
	Message *event.MessageEventContent `json:"message,omitempty"`
}

// allowed reports whether an account may act on the forum.
func (b *Bridge) allowed(user id.UserID) bool {
	return !b.ours(user) && slices.Contains(b.cfg.Matrix.AllowedServers, user.Homeserver())
}

// receive stores events from bridged rooms; commands are answered at once and never stored.
func (b *Bridge) receive(ctx context.Context, evt *event.Event) {
	if !b.allowed(evt.Sender) {
		return
	}
	job := queued{ID: evt.ID, Room: evt.RoomID, Sender: evt.Sender}
	if evt.Type == event.EventRedaction {
		job.Redacts = evt.Redacts
		if job.Redacts == "" {
			job.Redacts = evt.Content.AsRedaction().Redacts
		}
	} else {
		job.Message = evt.Content.AsMessage()
		withoutNUL(job.Message)
		withoutNUL(job.Message.NewContent)
		if isCommand(job.Message) {
			b.command(ctx, evt)
			return
		}
		if job.Message.MsgType == event.MsgNotice {
			return
		}
	}
	if evt.Type == event.EventRedaction && job.Redacts == "" {
		return
	}
	data, err := json.Marshal(job)
	if err != nil {
		b.log.Error("Matrix event not readable", "event", evt.ID, "error", err)
		return
	}
	b.enqueue(ctx, evt, data)
}

// enqueue insists until the event is stored: the homeserver will not send it again.
func (b *Bridge) enqueue(ctx context.Context, evt *event.Event, data []byte) {
	for {
		key, visible, err := b.db.RoomKey(ctx, evt.RoomID.String())
		if err == nil {
			if !visible || !strings.HasPrefix(key, "forum:") {
				return
			}
			err = b.db.Enqueue(ctx, evt.ID.String(), evt.RoomID.String(), data)
		}
		if err == nil {
			break
		}
		if store.Rejected(err) { // retrying data PostgreSQL refuses would block every later event
			b.log.Error("Matrix event dropped", "event", evt.ID, "error", err)
			return
		}
		b.log.Error("Matrix event not stored, retrying", "event", evt.ID, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// withoutNUL removes the one character PostgreSQL cannot keep in JSON.
func withoutNUL(msg *event.MessageEventContent) {
	if msg != nil {
		msg.Body = strings.ReplaceAll(msg.Body, "\x00", "")
		msg.FormattedBody = strings.ReplaceAll(msg.FormattedBody, "\x00", "")
	}
}

// drain writes queued events to the forum, one at a time and in order.
func (b *Bridge) drain(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		for b.step(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-b.wake:
		}
	}
}

func (b *Bridge) step(ctx context.Context) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	job, err := b.db.NextJob(ctx)
	if err != nil || job == nil {
		if err != nil && ctx.Err() == nil {
			b.log.Error("queue unavailable", "error", err)
		}
		return false
	}
	var q queued
	if err = json.Unmarshal(job.Event, &q); err == nil {
		err = b.safeDeliver(ctx, q)
	}
	switch {
	case err == nil:
		err = b.db.Finish(ctx, job.Seq, "")
	case ctx.Err() != nil:
		return false
	default:
		err = b.failed(ctx, job, q, err)
	}
	if err != nil {
		b.log.Error("queue not updated", "error", err)
	}
	return err == nil
}

// safeDeliver turns a crash into a failed job, so that one event cannot stop the bridge
// again at every restart.
func (b *Bridge) safeDeliver(ctx context.Context, q queued) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("delivery crashed: %v", cause)
		}
	}()
	return b.deliver(ctx, q)
}

// failed retries temporary problems (network, flood control) and reports the final failure.
func (b *Bridge) failed(ctx context.Context, job *store.Job, q queued, cause error) error {
	b.log.Warn("forum delivery failed", "event", q.ID, "attempt", job.Attempts+1, "error", cause)
	var refused *forum.Refusal
	limit := maxAttempts
	if errors.As(cause, &refused) {
		limit = refusedAttempts
	}
	if job.Attempts+1 < limit {
		return b.db.Retry(ctx, job.Seq, min(time.Duration(10<<job.Attempts)*time.Second, 5*time.Minute), cause.Error())
	}
	reason := "?"
	if refused != nil && refused.Reason != "" {
		reason = refused.Reason
	}
	b.notice(ctx, q.Room, q.ID, b.tr.T("refused", reason))
	return b.db.Finish(ctx, job.Seq, cause.Error())
}

func (b *Bridge) notice(ctx context.Context, room id.RoomID, about id.EventID, text string) {
	msg := &event.MessageEventContent{MsgType: event.MsgNotice, Body: text}
	if about != "" {
		msg.RelatesTo = &event.RelatesTo{InReplyTo: &event.InReplyTo{EventID: about}}
		if post, err := b.db.PostByEvent(ctx, about.String()); err == nil && post != nil {
			if root, err := b.db.ThreadRoot(ctx, post.ThreadID); err == nil && root != nil {
				if !b.cfg.Matrix.FlatReplies {
					msg.RelatesTo.SetThread(id.EventID(root.EventID), about)
				}
			}
		}
	}
	if _, err := b.as.BotIntent().SendMessageEvent(ctx, room, event.EventMessage, msg); err != nil {
		b.log.Warn("notice not sent", "room", room, "error", err)
	}
}

// author picks the forum account that writes for a Matrix user: their own, else the robot.
func (b *Bridge) author(ctx context.Context, user id.UserID) (session *forum.Session, viaBot bool, err error) {
	link, err := b.db.Link(ctx, user.String())
	if err != nil {
		return nil, false, err
	}
	if link != nil {
		token, err := b.sealer.open(link.Token, link.MXID)
		if err != nil {
			return nil, false, fmt.Errorf("open stored session: %w", err)
		}
		session, err = forum.NewSession(b.cfg.MyBB.URL, token)
		return session, false, err
	}
	session, err = b.robot(ctx)
	return session, true, err
}

func (b *Bridge) robot(ctx context.Context) (*forum.Session, error) {
	if b.bot != nil {
		return b.bot, nil
	}
	session, err := forum.NewSession(b.cfg.MyBB.URL, "")
	if err != nil {
		return nil, err
	}
	if err = session.Login(ctx, b.cfg.MyBB.BotUser, b.cfg.MyBB.BotPassword); err != nil {
		return nil, fmt.Errorf("robot login: %w", err)
	}
	b.bot = session
	return session, nil
}

// expired forgets a session the forum no longer accepts. A linked member's message is
// not sent under another name without their knowledge: they are told instead.
func (b *Bridge) expired(ctx context.Context, q queued, viaBot bool) error {
	if viaBot {
		b.bot = nil
		return forum.ErrLoggedOut
	}
	if err := b.db.DeleteLink(ctx, q.Sender.String()); err != nil {
		return err
	}
	b.notice(ctx, q.Room, q.ID, b.tr.T("expired"))
	return nil
}

// signed prefixes relayed messages with the Matrix author's name.
func (b *Bridge) signed(ctx context.Context, q queued, viaBot bool, text string) string {
	if !viaBot {
		return text
	}
	name := ""
	if member := b.as.BotIntent().Member(ctx, q.Room, q.Sender); member != nil {
		name = format.Name(member.Displayname)
	}
	// Display names are free to choose: the address says who really wrote.
	name = strings.TrimSpace(name + " (" + format.Name(q.Sender.String()) + ")")
	return "[b]" + b.tr.T("via", name) + "[/b]\n" + text
}

func (b *Bridge) deliver(ctx context.Context, q queued) error {
	if q.Redacts != "" {
		return b.deliverRemoval(ctx, q)
	}
	if q.Message == nil {
		return nil
	}
	if target := q.Message.RelatesTo.GetReplaceID(); target != "" {
		return b.deliverEdit(ctx, q, target)
	}
	return b.deliverNew(ctx, q)
}

func text(msg *event.MessageEventContent) (string, bool) {
	switch msg.MsgType {
	case event.MsgText, event.MsgEmote:
	default:
		return "", false
	}
	body := format.FromMatrix(msg.Body, msg.RelatesTo.GetReplyTo() != "")
	if runes := []rune(body); len(runes) > maxMessage {
		body = string(runes[:maxMessage])
	}
	if msg.MsgType == event.MsgEmote {
		body = "* " + body
	}
	return body, body != ""
}

type target struct {
	tid, fid       int64
	subject, title string
}

// destination tells where a new message goes: an existing thread, or a new one.
func (b *Bridge) destination(ctx context.Context, q queued, body string) (target, string, error) {
	relates := q.Message.RelatesTo
	parent := relates.GetThreadParent()
	if parent == "" {
		parent = relates.GetReplyTo()
	}
	if parent != "" {
		post, err := b.db.PostByEvent(ctx, parent.String())
		if err != nil || post == nil || post.RoomID != q.Room.String() {
			return target{}, "", err
		}
		first, err := b.reader.FirstPost(ctx, post.ThreadID)
		if err != nil || first == nil {
			return target{}, "", err
		}
		return target{tid: post.ThreadID, fid: post.ForumID, subject: "RE: " + first.Subject}, body, nil
	}
	rest, ok := strings.CutPrefix(body, topicPrefix)
	title, message, found := strings.Cut(rest, "\n")
	title, message = strings.TrimSpace(title), strings.TrimSpace(message)
	if !ok || !found || title == "" || message == "" {
		return target{}, "", nil
	}
	key, _, err := b.db.RoomKey(ctx, q.Room.String())
	if err != nil {
		return target{}, "", err
	}
	fid, err := strconv.ParseInt(strings.TrimPrefix(key, "forum:"), 10, 64)
	return target{fid: fid, subject: title, title: title}, message, err
}

func (b *Bridge) deliverNew(ctx context.Context, q queued) error {
	body, ok := text(q.Message)
	if !ok {
		b.notice(ctx, q.Room, q.ID, b.tr.T("no_media"))
		return nil
	}
	dest, body, err := b.destination(ctx, q, body)
	if err != nil {
		return err
	}
	if body == "" {
		b.notice(ctx, q.Room, q.ID, b.tr.T("no_topic"))
		return nil
	}
	if done, err := b.db.PostByEvent(ctx, q.ID.String()); err != nil || done != nil {
		return err
	}
	session, viaBot, err := b.author(ctx, q.Sender)
	if err != nil {
		return err
	}
	if !viaBot && dest.tid != 0 {
		merge, err := b.reader.WouldMerge(ctx, session.UserID(), dest.tid)
		if err != nil {
			return err
		}
		if merge { // MyBB would glue it to their previous post: relay it instead
			if session, err = b.robot(ctx); err != nil {
				return err
			}
			viaBot = true
		}
	}
	before, err := b.reader.LastPostID(ctx)
	if err != nil {
		return err
	}
	var said string
	message := b.signed(ctx, q, viaBot, body)
	if dest.tid == 0 {
		said, err = session.NewThread(ctx, dest.fid, dest.title, message)
	} else {
		said, err = session.Reply(ctx, dest.tid, dest.subject, message)
	}
	if errors.Is(err, forum.ErrLoggedOut) {
		return b.expired(ctx, q, viaBot)
	}
	// The database, not the returned page, says whether the post exists.
	ref, found, findErr := b.reader.Created(ctx, before, session.UserID(), dest.tid, dest.fid)
	if findErr != nil || !found {
		return errors.Join(err, findErr, &forum.Refusal{Reason: said})
	}
	shown, err := b.reader.Post(ctx, ref.ID)
	if err != nil {
		return err
	}
	if shown == nil {
		b.notice(ctx, q.Room, q.ID, b.tr.T("held"))
	}
	return b.db.SavePost(ctx, store.Post{ID: ref.ID, ThreadID: ref.ThreadID, ForumID: ref.ForumID,
		RoomID: q.Room.String(), EventID: q.ID.String(), Origin: store.FromMatrix,
		Sender: q.Sender.String(), Hash: ref.Hash, First: dest.tid == 0, ViaBot: viaBot, Held: shown == nil})
}

// ownPost finds the post an event created, if its Matrix author is the one asking.
func (b *Bridge) ownPost(ctx context.Context, eventID id.EventID, q queued) (*store.Post, error) {
	post, err := b.db.PostByEvent(ctx, eventID.String())
	if err != nil || post == nil || post.Origin != store.FromMatrix ||
		post.Sender != q.Sender.String() || post.RoomID != q.Room.String() {
		return nil, err
	}
	return post, nil
}

// session for changing an existing post must be the account that wrote it.
func (b *Bridge) writerOf(ctx context.Context, post *store.Post, q queued) (*forum.Session, error) {
	if post.ViaBot {
		return b.robot(ctx)
	}
	session, viaBot, err := b.author(ctx, q.Sender)
	if err != nil {
		return nil, err
	}
	if viaBot || session.UserID() == 0 {
		b.notice(ctx, q.Room, q.ID, b.tr.T("unchanged"))
		return nil, nil
	}
	return session, nil
}

func (b *Bridge) deliverEdit(ctx context.Context, q queued, original id.EventID) error {
	post, err := b.ownPost(ctx, original, q)
	if err != nil || post == nil || q.Message.NewContent == nil {
		return err
	}
	body, ok := text(q.Message.NewContent)
	if !ok {
		return nil
	}
	current, err := b.reader.Post(ctx, post.ID)
	if err != nil || current == nil {
		return err
	}
	subject := current.Subject
	if post.First {
		if rest, ok := strings.CutPrefix(body, topicPrefix); ok {
			title, message, _ := strings.Cut(rest, "\n")
			subject, body = strings.TrimSpace(title), strings.TrimSpace(message)
		}
	} else {
		subject = "RE: " + subject
	}
	session, err := b.writerOf(ctx, post, q)
	if err != nil || session == nil {
		return err
	}
	said, err := session.Edit(ctx, post.ID, subject, b.signed(ctx, q, post.ViaBot, body))
	if errors.Is(err, forum.ErrLoggedOut) {
		return b.expired(ctx, q, post.ViaBot)
	}
	if err != nil {
		return err
	}
	after, err := b.reader.Post(ctx, post.ID)
	if err != nil {
		return err
	}
	if after == nil || (after.Hash == post.Hash && said != "") {
		return &forum.Refusal{Reason: said}
	}
	post.Hash = after.Hash
	post.Edits = strings.TrimSpace(post.Edits + " " + q.ID.String())
	return b.db.SavePost(ctx, *post)
}

func (b *Bridge) deliverRemoval(ctx context.Context, q queued) error {
	post, err := b.ownPost(ctx, q.Redacts, q)
	if err != nil || post == nil {
		return err
	}
	if post.First {
		// Deleting an opening post takes the whole thread, other people's replies included.
		replies, err := b.reader.Replies(ctx, post.ThreadID)
		if err != nil {
			return err
		}
		if replies > 0 {
			b.notice(ctx, q.Room, "", b.tr.T("keep_first"))
			return nil
		}
	}
	session, err := b.writerOf(ctx, post, q)
	if err != nil || session == nil {
		return err
	}
	said, err := session.Delete(ctx, post.ID)
	if errors.Is(err, forum.ErrLoggedOut) {
		return b.expired(ctx, q, post.ViaBot)
	}
	if err != nil {
		return err
	}
	visible, exists, err := b.reader.Visibility(ctx, post.ID)
	if err != nil {
		return err
	}
	if exists && visible != -1 {
		return &forum.Refusal{Reason: said}
	}
	// The original is already redacted; its replacements still hold the text.
	post.EventID = ""
	return b.remove(ctx, *post)
}
