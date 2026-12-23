package bridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

// cutCommand recognises a command as the first word of a message and returns what follows.
func cutCommand(body, name string) (string, bool) {
	rest, ok := strings.CutPrefix(body, name)
	if !ok || (rest != "" && !strings.ContainsRune(" \n", rune(rest[0]))) {
		return "", false
	}
	return strings.TrimLeft(rest, " "), true
}

// bang says whether a text looks like a command. A mistyped one, a private message command
// above all, must never end up published.
func bang(body string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(body), "!")
	first, _ := utf8.DecodeRuneInString(rest)
	return ok && unicode.IsLetter(first)
}

// route sends a queued message where its room and its first word point to.
func (p *personal) route(ctx context.Context, s *forum.Session, q queued) error {
	key, err := p.db.MyRoomKey(ctx, q.Sender.String(), q.Room.String())
	if err != nil {
		return err
	}
	if key == pmKey {
		return p.writePM(ctx, s, q)
	}
	fid, err := strconv.ParseInt(strings.TrimPrefix(key, "forum:"), 10, 64)
	if err != nil {
		return err
	}
	body, _ := text(q.Message)
	if words, ok := cutCommand(body, "!search"); ok {
		return p.search(ctx, s, q, strings.TrimSpace(words))
	}
	if rest, ok := cutCommand(body, "!vote"); ok {
		return p.vote(ctx, s, q, fid, strings.Fields(rest))
	}
	if rest, ok := cutCommand(body, "!edit"); ok {
		return p.editOwn(ctx, s, q, fid, strings.TrimSpace(rest))
	}
	if rest, ok := cutCommand(body, "!delete"); ok && strings.TrimSpace(rest) == "" {
		return p.deleteOwn(ctx, s, q, fid)
	}
	return p.write(ctx, s, q, fid)
}

func (p *personal) search(ctx context.Context, s *forum.Session, q queued, words string) error {
	if words == "" {
		p.notice(ctx, q.Room, "", p.tr.T("search_usage"))
		return nil
	}
	found, said, err := s.Search(ctx, words)
	if err != nil {
		return err
	}
	lines := make([]string, 0, len(found))
	for _, f := range found {
		lines = append(lines, "• "+f.Title+"\n"+f.URL)
	}
	if len(lines) == 0 {
		lines = []string{p.tr.T("search_none", said)}
	}
	p.notice(ctx, q.Room, "", strings.Join(lines, "\n"))
	return nil
}

// target is the post a command answers. Only an explicit reply counts: clients add one by
// themselves to messages of a thread, and it must not decide what gets changed.
func (p *personal) target(ctx context.Context, q queued, fid int64) (*store.MyPost, error) {
	replied := q.Message.RelatesTo.GetNonFallbackReplyTo()
	if replied == "" {
		return nil, nil
	}
	post, err := p.db.MyPostByEvent(ctx, q.Sender.String(), replied.String())
	if err != nil || post == nil || post.ForumID != fid {
		return nil, err
	}
	return post, nil
}

// ownPost finds, for "!edit" and "!delete", a post of the account wherever it was written.
func (p *personal) ownPost(ctx context.Context, s *forum.Session, q queued, fid int64) (*store.MyPost, *forum.WebPage, error) {
	post, err := p.target(ctx, q, fid)
	if err != nil {
		return nil, nil, err
	}
	if post == nil {
		p.notice(ctx, q.Room, "", p.tr.T("edit_usage"))
		return nil, nil, nil
	}
	page, seen, err := onPage(ctx, s, post.ID)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case seen == nil || seen.AuthorID != s.UserID():
		p.notice(ctx, q.Room, "", p.tr.T("not_yours"))
	case post.Merged:
		p.notice(ctx, q.Room, "", p.tr.T("merged"))
	default:
		return post, page, nil
	}
	return nil, nil, nil
}

func (p *personal) editOwn(ctx context.Context, s *forum.Session, q queued, fid int64, body string) error {
	if body == "" {
		p.notice(ctx, q.Room, "", p.tr.T("edit_usage"))
		return nil
	}
	post, _, err := p.ownPost(ctx, s, q, fid)
	if err != nil || post == nil {
		return err
	}
	subject, err := s.FormSubject(ctx, fmt.Sprintf("editpost.php?pid=%d", post.ID))
	if err != nil {
		return err
	}
	said, err := s.Edit(ctx, post.ID, subject, body)
	if err != nil {
		return unsure(err)
	}
	_, now, err := onPage(ctx, s, post.ID)
	if err != nil {
		return unsure(err)
	}
	if now == nil || (now.Hash == post.Hash && said != "") {
		return outcome(said)
	}
	// What was typed in Matrix cannot be rewritten by the bridge, the rest can.
	if !post.FromMatrix {
		return p.amend(ctx, q.Room, *post, *now)
	}
	post.Hash = now.Hash
	return p.db.SaveMyPost(ctx, *post)
}

func (p *personal) deleteOwn(ctx context.Context, s *forum.Session, q queued, fid int64) error {
	post, page, err := p.ownPost(ctx, s, q, fid)
	if err != nil || post == nil {
		return err
	}
	if page.Number == 1 && page.Posts[0].ID == post.ID && len(page.Posts) > 1 {
		p.notice(ctx, q.Room, "", p.tr.T("keep_first"))
		return nil
	}
	said, err := s.Delete(ctx, post.ID)
	if err != nil {
		return unsure(err)
	}
	if _, still, err := onPage(ctx, s, post.ID); err != nil {
		return unsure(err)
	} else if still != nil {
		return outcome(said)
	}
	return p.discard(ctx, q.Room, *post, "")
}

// showPoll posts the poll of a thread once, under its first message.
func (p *personal) showPoll(ctx context.Context, owner string, room id.RoomID, tid int64, poll *forum.Poll) error {
	if poll == nil {
		return nil
	}
	key := fmt.Sprintf("poll:%s:%d:%d", room, tid, poll.ID)
	if done, err := p.db.Value(ctx, key); err != nil || done != "" {
		return err
	}
	root, err := p.root(ctx, owner, tid)
	if err != nil || root == "" {
		return err
	}
	// The same transaction after a failure cannot show the poll twice.
	msg := &event.MessageEventContent{MsgType: event.MsgNotice, Body: p.pollText(poll)}
	msg.RelatesTo = under(root, p.cfg.Matrix.FlatReplies)
	sent, err := p.as.BotIntent().SendMessageEvent(ctx, room, event.EventMessage, msg,
		mautrix.ReqSendEvent{TransactionID: key})
	if err != nil && !errors.Is(err, mautrix.MTooLarge) {
		return fmt.Errorf("poll: %w", err)
	}
	if err == nil {
		if err = p.db.SetValue(ctx, pollKey(owner, sent.EventID), strconv.FormatInt(tid, 10)); err != nil {
			return err
		}
	}
	return p.db.SetValue(ctx, key, "shown")
}

func (p *personal) pollText(poll *forum.Poll) string {
	out := strings.Join(poll.Lines, "\n")
	if poll.Open {
		out += "\n" + p.tr.T("vote_usage")
	}
	return out
}

func (p *personal) vote(ctx context.Context, s *forum.Session, q queued, fid int64, words []string) error {
	parent := q.Message.RelatesTo.GetThreadParent()
	if parent == "" {
		parent = q.Message.RelatesTo.GetReplyTo()
	}
	post, err := p.answered(ctx, q.Sender.String(), parent)
	if err != nil {
		return err
	}
	var choices []int
	for _, word := range words {
		if n, err := strconv.Atoi(word); err == nil && n > 0 && n <= 100 && !slices.Contains(choices, n) {
			choices = append(choices, n)
		}
	}
	if post == nil || post.ForumID != fid || len(choices) == 0 || len(choices) != len(words) {
		p.notice(ctx, q.Room, "", p.tr.T("vote_usage"))
		return nil
	}
	page, err := s.Thread(ctx, post.ThreadID, 1)
	if err != nil {
		return err
	}
	if page.Poll == nil || !page.Poll.Open || (!page.Poll.Multiple && len(choices) > 1) {
		p.notice(ctx, q.Room, q.ID, p.tr.T("vote_closed"))
		return nil
	}
	said, err := s.Vote(ctx, page.Poll, choices)
	if err != nil {
		return unsure(err)
	}
	after, err := s.Thread(ctx, post.ThreadID, 1)
	if err != nil {
		return unsure(err)
	}
	if after.Poll == nil || after.Poll.Open {
		return outcome(said)
	}
	p.notice(ctx, q.Room, q.ID, p.pollText(after.Poll))
	return nil
}
