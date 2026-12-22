package bridge

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

const (
	spaceKey = "space"
	// pace spaces the requests made to a forum we only have a member account on.
	pace = 500 * time.Millisecond
)

// personal is the mode where each person sees, in private rooms, what their own forum
// account sees. It is run by one goroutine per concern and guarded by Bridge.mu.
type personal struct {
	*Bridge
	sessions map[string]*forum.Session
	reread   map[string]time.Time
}

// RunPersonal serves the appservice and mirrors each linked account into its own space.
func (b *Bridge) RunPersonal(ctx context.Context) error {
	p := &personal{Bridge: b, sessions: map[string]*forum.Session{}, reread: map[string]time.Time{}}
	kick := make(chan struct{}, 1)
	b.keep = func(ctx context.Context, link store.Link, uid int64) error {
		if err := p.adopt(ctx, link, uid); err != nil {
			return err
		}
		select {
		case kick <- struct{}{}:
		default:
		}
		return nil
	}
	processor := appservice.NewEventProcessor(b.as)
	processor.ExecMode = appservice.Sync
	processor.On(event.EventMessage, p.receive)
	processor.On(event.EventRedaction, p.receive)
	processor.On(event.StateMember, b.invited)
	processor.On(event.EventEncrypted, b.encrypted)
	processor.Start(ctx)
	go b.as.Start()
	defer b.as.Stop()
	if err := b.waitForMatrix(ctx); err != nil {
		return err
	}
	b.as.Ready = true
	go p.drain(ctx)

	ticker := time.NewTicker(b.cfg.Sync.Interval)
	defer ticker.Stop()
	for {
		owners, err := b.db.Owners(ctx)
		if err != nil && ctx.Err() == nil {
			b.log.Error("linked accounts unavailable", "error", err)
		}
		for _, owner := range owners {
			if err = p.sync(ctx, owner); err != nil && ctx.Err() == nil {
				b.log.Error("synchronisation failed, will retry", "account", owner, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-kick:
		}
	}
}

// adopt links an account. Another forum account behind the same Matrix user starts from
// nothing: what the first one saw stays out of its rooms and out of reach of its session.
func (p *personal) adopt(ctx context.Context, link store.Link, uid int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	account := fmt.Sprintf("%s|%d", p.cfg.MyBB.URL, uid)
	old, err := p.db.Value(ctx, "account:"+link.MXID)
	if err != nil {
		return err
	}
	if old != "" && old != account {
		if err = p.db.Forget(ctx, link.MXID); err != nil {
			return err
		}
		delete(p.reread, link.MXID)
	}
	delete(p.sessions, link.MXID)
	if err = p.db.SetValue(ctx, "account:"+link.MXID, account); err != nil {
		return err
	}
	return p.db.SaveLink(ctx, link)
}

// session returns the forum session of a linked account, or nil. The caller holds mu.
func (p *personal) session(ctx context.Context, owner string) (*forum.Session, error) {
	link, err := p.db.Link(ctx, owner)
	if err != nil || link == nil {
		delete(p.sessions, owner)
		return nil, err
	}
	token, err := p.sealer.open(link.Token, owner)
	if err != nil {
		return nil, fmt.Errorf("open stored session: %w", err)
	}
	if cached := p.sessions[owner]; cached != nil && cached.Token() == token {
		return cached, nil
	}
	session, err := forum.NewSession(p.cfg.MyBB.URL, token)
	if err != nil {
		return nil, err
	}
	session.Pace = pace
	p.sessions[owner] = session
	return session, nil
}

// lost unlinks an account the forum no longer accepts and says so in its space, unless a
// newer login replaced the failed session meanwhile. The caller holds mu.
func (p *personal) lost(ctx context.Context, owner string, failed *forum.Session) error {
	if p.sessions[owner] != failed {
		return nil
	}
	delete(p.sessions, owner)
	if err := p.db.DeleteLink(ctx, owner); err != nil {
		return err
	}
	space, err := p.db.MyRoom(ctx, owner, spaceKey)
	if err == nil && space != "" {
		p.notice(ctx, id.RoomID(space), "", p.tr.T("expired"))
	}
	return err
}

func (p *personal) sync(ctx context.Context, owner string) error {
	p.mu.Lock()
	session, err := p.session(ctx, owner)
	p.mu.Unlock()
	if err != nil || session == nil {
		return err
	}
	err = p.syncForums(ctx, owner)
	if errors.Is(err, forum.ErrLoggedOut) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.lost(ctx, owner, session)
	}
	return err
}

// locked runs one step while no message is being written to the forum.
func (p *personal) locked(ctx context.Context, owner string, step func(*forum.Session) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	session, err := p.session(ctx, owner)
	if err != nil || session == nil {
		return err
	}
	return step(session)
}

func (p *personal) syncForums(ctx context.Context, owner string) error {
	var title, space string
	var forums []forum.Forum
	err := p.locked(ctx, owner, func(s *forum.Session) (err error) {
		if title, forums, err = s.Forums(ctx); err != nil {
			return err
		}
		space, err = p.room(ctx, owner, spaceKey, title, "")
		return err
	})
	if err != nil {
		return err
	}
	// Posts already known are read again now and then, to notice edits and removals.
	p.mu.Lock()
	last := p.reread[owner]
	p.mu.Unlock()
	full := time.Since(last) >= p.cfg.Sync.FullInterval
	for _, f := range forums {
		var room string
		var threads []forum.WebThread
		err = p.locked(ctx, owner, func(s *forum.Session) (err error) {
			if room, err = p.room(ctx, owner, fmt.Sprintf("forum:%d", f.ID), f.Name, space); err != nil {
				return err
			}
			threads, err = s.Threads(ctx, f.ID)
			return err
		})
		if errors.Is(err, forum.ErrLoggedOut) {
			return err
		}
		if err != nil {
			p.log.Error("forum not read", "fid", f.ID, "error", err)
			continue
		}
		for _, thread := range slices.Backward(threads) { // oldest activity first
			err = p.locked(ctx, owner, func(s *forum.Session) error {
				return p.syncThread(ctx, s, owner, f.ID, id.RoomID(room), thread, full)
			})
			if errors.Is(err, forum.ErrLoggedOut) || ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
			if err != nil {
				p.log.Error("thread not read", "tid", thread.ID, "error", err)
			}
		}
	}
	if full {
		p.mu.Lock()
		p.reread[owner] = time.Now()
		p.mu.Unlock()
	}
	return nil
}

// room returns the room of one person for a key, creating it with only them invited.
func (p *personal) room(ctx context.Context, owner, key, name, space string) (string, error) {
	existing, err := p.db.MyRoom(ctx, owner, key)
	if err != nil || existing != "" {
		return existing, err
	}
	nobody := 100 // the room shows one person's view of the forum: no further invitations
	levels := &event.PowerLevelsEventContent{InvitePtr: &nobody}
	req := &mautrix.ReqCreateRoom{
		Name: name, Preset: "private_chat", Invite: []id.UserID{id.UserID(owner)}, PowerLevelOverride: levels,
		CreationContent: map[string]any{"m.federate": p.cfg.Matrix.Federate},
	}
	if space == "" {
		req.CreationContent["type"] = event.RoomTypeSpace
		levels.EventsDefault = 50
	}
	created, err := p.as.BotIntent().CreateRoom(ctx, req)
	if err != nil {
		return "", fmt.Errorf("create room: %w", err)
	}
	if space == "" {
		p.setLogo(ctx, created.RoomID)
	} else if err = p.attach(ctx, space, created.RoomID.String(), true); err != nil {
		return "", fmt.Errorf("add to space: %w", err)
	}
	return created.RoomID.String(), p.db.SaveMyRoom(ctx, owner, key, created.RoomID.String())
}

// setLogo gives the space the logo the forum itself serves.
func (p *personal) setLogo(ctx context.Context, room id.RoomID) {
	uri, err := p.copyPicture(ctx, p.as.BotIntent(), strings.TrimRight(p.cfg.MyBB.URL, "/")+"/images/logo.png")
	if err == nil {
		_, err = p.as.BotIntent().SetRoomAvatar(ctx, room, uri)
	}
	if err != nil {
		p.log.Warn("logo not copied", "error", err)
	}
}

// syncThread carries the latest page of a thread over, when it moved or when asked to.
func (p *personal) syncThread(ctx context.Context, s *forum.Session, owner string, fid int64, room id.RoomID, t forum.WebThread, full bool) error {
	mark, seen, err := p.db.ThreadMark(ctx, owner, t.ID)
	if err != nil || (seen && mark == t.Mark && !full) || (!seen && !p.cfg.Sync.InitialImport && p.reread[owner].IsZero()) {
		return err
	}
	page, err := s.Thread(ctx, t.ID, 0)
	if err != nil {
		return err
	}
	if len(page.Posts) == 0 {
		return errors.New("no post found on the page: the theme may not be supported")
	}
	known, err := p.db.MyThread(ctx, owner, t.ID)
	if err != nil {
		return err
	}
	// Many new replies can push some onto the previous page.
	if page.Number > 1 && len(known) > 0 && page.Posts[0].ID > known[len(known)-1].ID {
		previous, err := s.Thread(ctx, t.ID, page.Number-1)
		if err != nil {
			return err
		}
		page.Posts = append(previous.Posts, page.Posts...)
	}
	if err = p.drop(ctx, room, known, page.Posts); err != nil {
		return err
	}
	for i, post := range page.Posts {
		index := slices.IndexFunc(known, func(k store.MyPost) bool { return k.ID == post.ID })
		switch {
		case index < 0:
			err = p.show(ctx, owner, fid, room, t, post, i == 0 && page.Number == 1)
		case known[index].Hash != post.Hash && !known[index].FromMatrix:
			err = p.amend(ctx, room, known[index], post)
		}
		if err != nil {
			return fmt.Errorf("post %d: %w", post.ID, err)
		}
	}
	return p.db.SaveThreadMark(ctx, owner, t.ID, t.Mark)
}

// drop redacts posts that are no longer on the part of the thread just read.
func (p *personal) drop(ctx context.Context, room id.RoomID, known []store.MyPost, shown []forum.WebPost) error {
	for _, old := range known {
		if old.ID < shown[0].ID || slices.ContainsFunc(shown, func(s forum.WebPost) bool { return s.ID == old.ID }) {
			continue
		}
		for _, target := range append(strings.Fields(old.Edits), old.EventID) {
			_, err := p.as.BotIntent().RedactEvent(ctx, room, id.EventID(target),
				mautrix.ReqRedact{TxnID: "mybb_gone_" + target})
			if err != nil {
				return fmt.Errorf("redact: %w", err)
			}
		}
		// A post restored later must not reuse the transaction of the redacted event.
		if err := p.db.SetValue(ctx, generation(room, old.ID), old.EventID); err != nil {
			return err
		}
		if err := p.db.DeleteMyPost(ctx, old.Owner, old.ID); err != nil {
			return err
		}
	}
	return nil
}

// webContent builds a message whose encoded size stays well under the Matrix event limit:
// escaping can make it several times larger than the text, and an edit carries it twice.
func webContent(post forum.WebPost, title string) *event.MessageEventContent {
	body, markup := post.Text, post.HTML
	for {
		msg := &event.MessageEventContent{MsgType: event.MsgText, Body: body}
		if markup != "" {
			msg.Format, msg.FormattedBody = event.FormatHTML, markup
		}
		if title != "" {
			msg.Body = title + "\n\n" + msg.Body
			if markup != "" {
				msg.FormattedBody = "<h4>" + event.TextToHTML(title) + "</h4>" + markup
			}
		}
		encoded, err := json.Marshal(msg)
		if err == nil && len(encoded) <= maxContent {
			return msg
		}
		runes := []rune(body)
		switch {
		case markup != "":
			markup = ""
		case len(runes) > 8: // short enough, halving plus the ellipsis would stop shrinking
			body = string(runes[:len(runes)/2]) + "…"
		default:
			body, title = "…", ""
		}
	}
}

// skipTooLarge lets one post the server will never accept not hold back its whole thread.
func (p *personal) skipTooLarge(err error, pid int64) error {
	if errors.Is(err, mautrix.MTooLarge) {
		p.log.Warn("post too large for Matrix, skipped", "pid", pid)
		return nil
	}
	return err
}

func generation(room id.RoomID, pid int64) string { return fmt.Sprintf("gone:%s:%d", room, pid) }

// ownGhost is a ghost seen by one person only: names read with their account never reach
// somebody else's rooms. The identifier cannot be guessed without the bridge's secret.
func (p *personal) ownGhost(owner string, uid int64, name string) id.UserID {
	seed := owner
	if uid == 0 { // guests and removed accounts share no identity
		seed += "\x00" + name
	}
	mac := hmac.New(sha256.New, []byte(p.cfg.SecretKey))
	mac.Write([]byte(seed))
	return id.NewUserID(fmt.Sprintf("%s%x_%d", ghostPrefix, mac.Sum(nil)[:8], uid), p.cfg.Matrix.Domain)
}

func (p *personal) author(ctx context.Context, owner string, post forum.WebPost) (*appservice.IntentAPI, error) {
	intent := p.as.Intent(p.ownGhost(owner, post.AuthorID, post.Author))
	if err := intent.EnsureRegistered(ctx); err != nil {
		return nil, fmt.Errorf("register ghost: %w", err)
	}
	if rest, ok := strings.CutPrefix(post.Avatar, strings.TrimRight(p.cfg.MyBB.URL, "/")+"/"); ok {
		post.Avatar = "./" + rest
	}
	key := "profile:" + intent.UserID.String()
	profile := post.Author + "\n" + post.Avatar
	old, err := p.db.Value(ctx, key)
	if err != nil || old == profile {
		return intent, err
	}
	if err = intent.SetDisplayName(ctx, post.Author); err != nil {
		return nil, fmt.Errorf("name ghost: %w", err)
	}
	if err = p.setAvatar(ctx, intent, post.Avatar); err != nil {
		p.log.Warn("avatar not copied", "uid", post.AuthorID, "error", err)
	}
	return intent, p.db.SetValue(ctx, key, profile)
}

// root is the event a thread hangs from: its oldest post in the room.
func (p *personal) root(ctx context.Context, owner string, tid int64) (id.EventID, error) {
	known, err := p.db.MyThread(ctx, owner, tid)
	if err != nil || len(known) == 0 {
		return "", err
	}
	return id.EventID(known[0].EventID), nil
}

func (p *personal) show(ctx context.Context, owner string, fid int64, room id.RoomID, t forum.WebThread, post forum.WebPost, first bool) error {
	root, err := p.root(ctx, owner, t.ID)
	if err != nil {
		return err
	}
	title := ""
	if root == "" {
		title = t.Title
	}
	msg := webContent(post, title)
	if root != "" {
		msg.RelatesTo = (&event.RelatesTo{}).SetThread(root, root)
	}
	intent, err := p.author(ctx, owner, post)
	if err != nil {
		return err
	}
	if err = p.as.BotIntent().EnsureInvited(ctx, room, intent.UserID); err != nil {
		return fmt.Errorf("invite author: %w", err)
	}
	if err = intent.EnsureJoined(ctx, room); err != nil {
		return fmt.Errorf("join room: %w", err)
	}
	gone, err := p.db.Value(ctx, generation(room, post.ID))
	if err != nil {
		return err
	}
	sent, err := intent.SendMessageEvent(ctx, room, event.EventMessage, msg,
		mautrix.ReqSendEvent{TransactionID: fmt.Sprintf("my_%s_%d_%s_%t_%s", room, post.ID, post.Hash, first, gone)})
	if err != nil {
		return p.skipTooLarge(fmt.Errorf("send: %w", err), post.ID)
	}
	return p.db.SaveMyPost(ctx, store.MyPost{Owner: owner, ID: post.ID, ThreadID: t.ID, ForumID: fid,
		EventID: sent.EventID.String(), Hash: post.Hash})
}

func (p *personal) amend(ctx context.Context, room id.RoomID, old store.MyPost, post forum.WebPost) error {
	intent, err := p.author(ctx, old.Owner, post)
	if err != nil {
		return err
	}
	msg := webContent(post, "")
	msg.SetEdit(id.EventID(old.EventID))
	sent, err := intent.SendMessageEvent(ctx, room, event.EventMessage, msg)
	if err != nil {
		return p.skipTooLarge(fmt.Errorf("send edit: %w", err), post.ID)
	}
	old.Hash, old.Edits = post.Hash, strings.TrimSpace(old.Edits+" "+sent.EventID.String())
	return p.db.SaveMyPost(ctx, old)
}

// receive stores what the owner of a room writes in it. Nobody else is listened to.
func (p *personal) receive(ctx context.Context, evt *event.Event) {
	if !p.allowed(evt.Sender) {
		return
	}
	job := queued{ID: evt.ID, Room: evt.RoomID, Sender: evt.Sender}
	if evt.Type == event.EventRedaction {
		job.Redacts = evt.Redacts
		if job.Redacts == "" {
			job.Redacts = evt.Content.AsRedaction().Redacts
		}
		if job.Redacts == "" {
			return
		}
	} else {
		job.Message = evt.Content.AsMessage()
		withoutNUL(job.Message)
		withoutNUL(job.Message.NewContent)
		if isCommand(job.Message) {
			p.command(ctx, evt)
			return
		}
		if job.Message.MsgType == event.MsgNotice {
			return
		}
	}
	data, err := json.Marshal(job)
	for err == nil {
		var key string
		if key, err = p.db.MyRoomKey(ctx, evt.Sender.String(), evt.RoomID.String()); err == nil {
			if !strings.HasPrefix(key, "forum:") {
				return
			}
			err = p.db.Enqueue(ctx, evt.ID.String(), evt.RoomID.String(), data)
		}
		if err == nil || store.Rejected(err) {
			break
		}
		p.log.Error("Matrix event not stored, retrying", "event", evt.ID, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
			err = nil
		}
	}
	if err != nil {
		p.log.Error("Matrix event dropped", "event", evt.ID, "error", err)
		return
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *personal) drain(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		for p.step(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-p.wake:
		}
	}
}

// errUnsure marks a failure after which the forum may have accepted the message.
var errUnsure = errors.New("outcome unknown")

func unsure(err error) error {
	var refused *forum.Refusal
	if err == nil || errors.As(err, &refused) || errors.Is(err, forum.ErrLoggedOut) {
		return err
	}
	return errors.Join(errUnsure, err)
}

// step writes one queued event. A job is never attempted twice: a page lost after the
// forum accepted the message, or a restart, would post it again.
func (p *personal) step(ctx context.Context) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	job, err := p.db.NextJob(ctx)
	if err != nil || job == nil {
		return false
	}
	var q queued
	if err = json.Unmarshal(job.Event, &q); err == nil {
		if job.Attempts > 0 {
			err = errUnsure
		} else if err = p.db.Claim(ctx, job.Seq); err != nil {
			p.log.Error("queue not updated", "error", err)
			return false
		} else {
			err = p.safe(ctx, q)
		}
	}
	if ctx.Err() != nil {
		return false
	}
	failure := ""
	if err != nil {
		failure = err.Error()
		p.log.Warn("forum delivery failed", "event", q.ID, "error", err)
		text := p.tr.T("unsure")
		var refused *forum.Refusal
		if errors.As(err, &refused) {
			text = p.tr.T("refused", cmp.Or(refused.Reason, "?"))
		}
		p.notice(ctx, q.Room, "", text)
	}
	if err = p.db.Finish(ctx, job.Seq, failure); err != nil {
		p.log.Error("queue not updated", "error", err)
		return false
	}
	return true
}

func (p *personal) safe(ctx context.Context, q queued) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("delivery crashed: %v", cause)
		}
	}()
	owner := q.Sender.String()
	session, err := p.session(ctx, owner)
	if err != nil || session == nil {
		if err == nil {
			p.notice(ctx, q.Room, "", p.tr.T("expired"))
		}
		return err
	}
	switch {
	case q.Redacts != "":
		err = p.remove(ctx, session, q)
	case q.Message == nil:
	case q.Message.RelatesTo.GetReplaceID() != "":
		err = p.change(ctx, session, q)
	default:
		err = p.write(ctx, session, q)
	}
	if errors.Is(err, forum.ErrLoggedOut) {
		return p.lost(ctx, owner, session)
	}
	return err
}

func (p *personal) write(ctx context.Context, s *forum.Session, q queued) error {
	body, ok := text(q.Message)
	if !ok {
		p.notice(ctx, q.Room, "", p.tr.T("no_media"))
		return nil
	}
	owner := q.Sender.String()
	key, err := p.db.MyRoomKey(ctx, owner, q.Room.String())
	if err != nil {
		return err
	}
	fid, err := strconv.ParseInt(strings.TrimPrefix(key, "forum:"), 10, 64)
	if err != nil {
		return err
	}
	parent := q.Message.RelatesTo.GetThreadParent()
	if parent == "" {
		parent = q.Message.RelatesTo.GetReplyTo()
	}
	if parent == "" {
		return p.open(ctx, s, q, fid, body)
	}
	post, err := p.db.MyPostByEvent(ctx, owner, parent.String())
	if err != nil || post == nil || post.ForumID != fid {
		return err
	}
	before, err := s.Thread(ctx, post.ThreadID, 0)
	if err != nil {
		return err
	}
	subject, err := s.FormSubject(ctx, fmt.Sprintf("newreply.php?tid=%d", post.ThreadID))
	if err != nil {
		return err
	}
	said, err := s.Reply(ctx, post.ThreadID, subject, body)
	if err != nil {
		return unsure(err)
	}
	after, err := s.Thread(ctx, post.ThreadID, 0)
	if err != nil {
		return unsure(err)
	}
	var highest int64
	old := map[int64]string{}
	for _, b := range before.Posts {
		highest, old[b.ID] = max(highest, b.ID), b.Hash
	}
	for _, a := range after.Posts {
		if a.AuthorID != s.UserID() {
			continue
		}
		if a.ID > highest {
			return p.db.SaveMyPost(ctx, store.MyPost{Owner: owner, ID: a.ID, ThreadID: post.ThreadID,
				ForumID: fid, EventID: q.ID.String(), Hash: a.Hash, FromMatrix: true})
		}
		// MyBB appended it to the previous post: remember the new text so it is not echoed.
		if hash, seen := old[a.ID]; seen && hash != a.Hash {
			known, err := p.db.MyThread(ctx, owner, post.ThreadID)
			if i := slices.IndexFunc(known, func(k store.MyPost) bool { return k.ID == a.ID }); err == nil && i >= 0 {
				known[i].Hash, known[i].Merged = a.Hash, true
				return p.db.SaveMyPost(ctx, known[i])
			}
			return err
		}
	}
	return outcome(said)
}

// outcome reads a write that left no trace: with a reason the forum refused, without one
// nothing can be told.
func outcome(said string) error {
	if said == "" {
		return errUnsure
	}
	return &forum.Refusal{Reason: said}
}

// open starts a new thread from a "!topic" message.
func (p *personal) open(ctx context.Context, s *forum.Session, q queued, fid int64, body string) error {
	rest, ok := strings.CutPrefix(body, topicPrefix)
	title, message, _ := strings.Cut(rest, "\n")
	title, message = strings.TrimSpace(title), strings.TrimSpace(message)
	if !ok || title == "" || message == "" {
		p.notice(ctx, q.Room, "", p.tr.T("no_topic"))
		return nil
	}
	before, err := s.Threads(ctx, fid)
	if err != nil {
		return err
	}
	said, err := s.NewThread(ctx, fid, title, message)
	if err != nil {
		return unsure(err)
	}
	after, err := s.Threads(ctx, fid)
	if err != nil {
		return unsure(err)
	}
	for _, t := range after {
		if t.Title != strings.Join(strings.Fields(title), " ") ||
			slices.ContainsFunc(before, func(b forum.WebThread) bool { return b.ID == t.ID }) {
			continue
		}
		page, err := s.Thread(ctx, t.ID, 0)
		if err != nil || len(page.Posts) == 0 || page.Posts[0].AuthorID != s.UserID() {
			return unsure(err)
		}
		return p.db.SaveMyPost(ctx, store.MyPost{Owner: q.Sender.String(), ID: page.Posts[0].ID, ThreadID: t.ID,
			ForumID: fid, EventID: q.ID.String(), Hash: page.Posts[0].Hash, FromMatrix: true})
	}
	return outcome(said)
}

// mine finds the post an event of this room created.
func (p *personal) mine(ctx context.Context, q queued, target id.EventID) (*store.MyPost, error) {
	post, err := p.db.MyPostByEvent(ctx, q.Sender.String(), target.String())
	if err != nil || post == nil || !post.FromMatrix {
		return nil, err
	}
	key, err := p.db.MyRoomKey(ctx, q.Sender.String(), q.Room.String())
	if err != nil || key != fmt.Sprintf("forum:%d", post.ForumID) {
		return nil, err
	}
	if post.Merged {
		p.notice(ctx, q.Room, "", p.tr.T("merged"))
		return nil, nil
	}
	return post, nil
}

// onPage reads the page holding a post, wherever it is in the thread.
func onPage(ctx context.Context, s *forum.Session, pid int64) (*forum.WebPage, *forum.WebPost, error) {
	page, err := s.PostPage(ctx, pid)
	if err != nil {
		return nil, nil, err
	}
	for i := range page.Posts {
		if page.Posts[i].ID == pid {
			return page, &page.Posts[i], nil
		}
	}
	return page, nil, nil
}

func (p *personal) change(ctx context.Context, s *forum.Session, q queued) error {
	post, err := p.mine(ctx, q, q.Message.RelatesTo.GetReplaceID())
	if err != nil || post == nil || q.Message.NewContent == nil {
		return err
	}
	body, ok := text(q.Message.NewContent)
	if !ok {
		return nil
	}
	if _, before, err := onPage(ctx, s, post.ID); err != nil || before == nil {
		return cmp.Or(err, errUnsure)
	}
	// The subject goes back exactly as the forum has it.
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
	post.Hash, post.Edits = now.Hash, strings.TrimSpace(post.Edits+" "+q.ID.String())
	return p.db.SaveMyPost(ctx, *post)
}

func (p *personal) remove(ctx context.Context, s *forum.Session, q queued) error {
	post, err := p.mine(ctx, q, q.Redacts)
	if err != nil || post == nil {
		return err
	}
	page, seen, err := onPage(ctx, s, post.ID)
	if err != nil || seen == nil { // nothing can be concluded about a post we cannot see
		return cmp.Or(err, errUnsure)
	}
	// Deleting an opening post would take everyone's replies with it.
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
	return p.db.DeleteMyPost(ctx, post.Owner, post.ID)
}
