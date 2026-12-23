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
	// maxSubject is the longest subject MyBB takes.
	maxSubject = 85
	// maxForumPages stops a walk through a topic list that would not end.
	maxForumPages = 500
	// pace spaces the requests made to a forum we only have a member account on.
	pace = 500 * time.Millisecond
)

// personal is the mode where each person sees, in private rooms, what their own forum
// account sees. It is run by one goroutine per concern and guarded by Bridge.mu.
type personal struct {
	*Bridge
	sessions map[string]*forum.Session
	reread   map[string]time.Time
	freshed  map[string]time.Time       // last look at the recently active threads
	marks    map[string]string          // forum index lines already followed up, lost on restart
	tries    map[string]int             // failures of each attachment, guarded by mu
	relinked map[string]int             // times the forum account behind a person changed, guarded by mu
	puppets  map[string]*mautrix.Client // clients writing as people themselves, guarded by mu
}

// RunPersonal serves the appservice and mirrors each linked account into its own space.
func (b *Bridge) RunPersonal(ctx context.Context) error {
	p := &personal{Bridge: b, sessions: map[string]*forum.Session{}, reread: map[string]time.Time{}, freshed: map[string]time.Time{}, marks: map[string]string{},
		tries: map[string]int{}, relinked: map[string]int{},
		puppets: map[string]*mautrix.Client{}}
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
		p.relinked[link.MXID]++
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
	p.mu.Lock()
	pass := context.WithValue(ctx, passKey{}, p.relinked[owner])
	p.mu.Unlock()
	err = p.syncForums(pass, owner)
	if errors.Is(err, errRelinked) {
		return nil // the next pass starts over with the new account
	}
	if errors.Is(err, forum.ErrLoggedOut) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.lost(ctx, owner, session)
	}
	return err
}

type passKey struct{}

var errRelinked = errors.New("another forum account was linked")

// locked runs one step while no message is being written to the forum.
func (p *personal) locked(ctx context.Context, owner string, step func(*forum.Session) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if since, ok := ctx.Value(passKey{}).(int); ok && since != p.relinked[owner] {
		return errRelinked
	}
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
	if err = p.repair(ctx, owner); err != nil {
		p.log.Warn("duplicates not cleaned, will retry", "error", err)
	}
	if err = p.locked(ctx, owner, func(s *forum.Session) error {
		p.puppet(ctx, owner) // asked once, under the lock that guards the answer
		return nil
	}); err != nil {
		return err
	}
	if err = p.claimOwn(ctx, owner); err != nil {
		p.log.Warn("own messages not taken over, will retry", "error", err)
	}
	// Posts already known are read again now and then, to notice edits and removals.
	p.mu.Lock()
	last := p.reread[owner]
	p.mu.Unlock()
	full := time.Since(last) >= p.cfg.Sync.FullInterval
	for _, f := range forums {
		if err = p.syncForum(ctx, owner, space, f, full); errors.Is(err, forum.ErrLoggedOut) || errors.Is(err, errRelinked) || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		} else if err != nil {
			p.log.Error("forum not read, will retry", "fid", f.ID, "error", err)
		}
	}
	if err = p.refresh(ctx, owner, full); err != nil {
		return err
	}
	if p.cfg.Sync.PrivateMessages {
		if err = p.syncPMs(ctx, owner, space); errors.Is(err, forum.ErrLoggedOut) {
			return err
		} else if err != nil {
			p.log.Error("private messages not read", "error", err)
		}
	}
	if full {
		p.mu.Lock()
		p.reread[owner] = time.Now()
		p.mu.Unlock()
	}
	return nil
}

// refresh reads again the threads last written in. An edit or a removal moves no list of the
// forum, so only reading the thread shows it.
func (p *personal) refresh(ctx context.Context, owner string, full bool) error {
	p.mu.Lock()
	last := p.freshed[owner]
	if full || time.Since(last) >= p.cfg.Sync.RecentInterval {
		p.freshed[owner] = time.Now()
	}
	p.mu.Unlock()
	if full || time.Since(last) < p.cfg.Sync.RecentInterval {
		return nil // a full pass has just read them
	}
	threads, err := p.db.RecentThreads(ctx, owner, p.cfg.Sync.RecentThreads)
	if err != nil {
		return err
	}
	for _, recent := range threads {
		err = p.locked(ctx, owner, func(s *forum.Session) error {
			room, err := p.db.MyRoom(ctx, owner, fmt.Sprintf("forum:%d", recent.ForumID))
			if err != nil || room == "" {
				return err
			}
			mark, _, err := p.db.ThreadMark(ctx, owner, recent.ID)
			if err != nil {
				return err
			}
			thread := forum.WebThread{ID: recent.ID, Mark: mark}
			return p.syncThread(ctx, s, owner, recent.ForumID, id.RoomID(room), thread, true)
		})
		if errors.Is(err, forum.ErrLoggedOut) || errors.Is(err, errRelinked) || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		} else if err != nil {
			p.log.Warn("thread not read again", "tid", recent.ID, "error", err)
		}
	}
	return nil
}

// claimOwn runs claim with the session of the account; claim locks thread by thread.
func (p *personal) claimOwn(ctx context.Context, owner string) error {
	p.mu.Lock()
	session, err := p.session(ctx, owner)
	p.mu.Unlock()
	if err != nil || session == nil {
		return err
	}
	return p.claim(ctx, session, owner)
}

// syncForum reads a forum when its line on the index moved, which spares most requests.
func (p *personal) syncForum(ctx context.Context, owner, space string, f forum.Forum, full bool) error {
	key := fmt.Sprintf("%s|%d", owner, f.ID)
	p.mu.Lock()
	seen := p.marks[key]
	p.mu.Unlock()
	// The older pages of a forum are walked through once; afterwards only the first one.
	known, err := p.db.MyRoom(ctx, owner, fmt.Sprintf("forum:%d", f.ID))
	if err != nil {
		return err
	}
	done, err := p.db.Value(ctx, "backfill:"+known)
	if err != nil {
		return err
	}
	backfill := p.cfg.Sync.InitialImport && (known == "" || done == "")
	if !full && !backfill && f.Mark != "" && f.Mark == seen {
		return nil
	}
	var room string
	var threads []forum.WebThread
	pages, recent := 1, 0
	if backfill {
		pages = cmp.Or(p.cfg.Sync.ForumPages, maxForumPages)
	}
	err = p.locked(ctx, owner, func(s *forum.Session) (err error) {
		room, err = p.room(ctx, owner, fmt.Sprintf("forum:%d", f.ID), f.Name, space)
		return err
	})
	for page := 1; err == nil && page <= pages; page++ {
		err = p.locked(ctx, owner, func(s *forum.Session) error {
			listed, err := s.Threads(ctx, f.ID, page)
			fresh := 0
			for _, t := range listed {
				if !slices.ContainsFunc(threads, func(k forum.WebThread) bool { return k.ID == t.ID }) {
					threads = append(threads, t)
					fresh++
				}
			}
			if fresh == 0 { // past the last page, or only the pinned threads again
				pages = page
			}
			if page == 1 {
				recent = len(threads)
			}
			return err
		})
	}
	if err != nil {
		return err
	}
	var failed error
	for i, thread := range slices.Backward(threads) { // oldest activity first
		// Only recently active threads are worth reading again while nothing moved.
		err = p.locked(ctx, owner, func(s *forum.Session) error {
			return p.syncThread(ctx, s, owner, f.ID, id.RoomID(room), thread, full && i < recent)
		})
		if errors.Is(err, forum.ErrLoggedOut) || errors.Is(err, errRelinked) || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if err != nil {
			p.log.Error("thread not read", "tid", thread.ID, "error", err)
			failed = err
		}
	}
	p.mu.Lock()
	// A thread that never reads must not have the whole topic list walked at every pass.
	if failed != nil && backfill {
		p.tries["backfill:"+key]++
	}
	given := p.tries["backfill:"+key] >= fileTries
	if failed == nil || given {
		p.marks[key] = f.Mark
	}
	p.mu.Unlock()
	if backfill && (failed == nil || given) {
		return p.db.SetValue(ctx, "backfill:"+room, "done")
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
	return p.carry(ctx, s, owner, fid, room, t, seen)
}

// carry publishes what a thread holds; one not seen yet brings its earlier pages.
func (p *personal) carry(ctx context.Context, s *forum.Session, owner string, fid int64, room id.RoomID, t forum.WebThread, seen bool) error {
	page, err := s.Thread(ctx, t.ID, 0)
	if err != nil {
		return err
	}
	// A removed post left alone on the last page empties it: what is before tells.
	if len(page.Posts) == 0 && page.Number > 1 {
		if page, err = s.Thread(ctx, t.ID, page.Number-1); err != nil {
			return err
		}
	}
	if len(page.Posts) == 0 {
		return errors.New("no post found on the page: the theme may not be supported")
	}
	known, err := p.db.MyThread(ctx, owner, t.ID)
	if err != nil {
		return err
	}
	// A thread met for the first time brings its earlier pages, oldest first.
	if !seen && page.Number > 1 {
		var earlier []forum.WebPost
		for n := max(1, page.Number-p.cfg.Sync.HistoryPages+1); n < page.Number; n++ {
			older, err := s.Thread(ctx, t.ID, n)
			if err != nil {
				return err
			}
			earlier = append(earlier, older.Posts...)
			page.First = page.First || n == 1
		}
		// Some pages repeat posts: showing one twice would make the copy hide the original.
		page.Posts = unique(append(earlier, page.Posts...))
	}
	// Many new replies can push some onto the previous page.
	if page.Number > 1 && len(known) > 0 && page.Posts[0].ID > known[len(known)-1].ID {
		previous, err := s.Thread(ctx, t.ID, page.Number-1)
		if err != nil {
			return err
		}
		page.Posts = unique(append(previous.Posts, page.Posts...))
	}
	if err = p.drop(ctx, room, known, page.Posts); err != nil {
		return err
	}
	for i, post := range page.Posts {
		index := slices.IndexFunc(known, func(k store.MyPost) bool { return k.ID == post.ID })
		switch {
		case index < 0:
			err = p.show(ctx, owner, s.UserID(), fid, room, t, post, i == 0 && (page.Number == 1 || page.First))
		case known[index].Hash == post.Hash:
		case !known[index].FromMatrix:
			err = p.amend(ctx, room, known[index], post)
		case !known[index].Merged && p.puppet(ctx, owner) != nil:
			// A message typed in Matrix follows the forum too. It is then held to the rules of
			// what was written there: its text no longer is what was typed.
			old := known[index]
			old.FromMatrix, old.Own = false, true
			err = p.amend(ctx, room, old, post)
		}
		if err != nil {
			return fmt.Errorf("post %d: %w", post.ID, err)
		}
	}
	if err = p.showPoll(ctx, owner, room, t.ID, page.Poll); err != nil {
		return err
	}
	// Files come last: one that fails leaves every message in place and is tried again.
	var failed error
	for _, post := range page.Posts {
		failed = errors.Join(failed, p.showFiles(ctx, s, owner, room, t.ID, post))
	}
	if failed != nil {
		return failed
	}
	return p.db.SaveThreadMark(ctx, owner, t.ID, t.Mark)
}

func unique(posts []forum.WebPost) []forum.WebPost {
	slices.SortStableFunc(posts, func(a, b forum.WebPost) int { return cmp.Compare(a.ID, b.ID) })
	return slices.CompactFunc(posts, func(a, b forum.WebPost) bool { return a.ID == b.ID })
}

// drop redacts posts that are no longer on the part of the thread just read.
func (p *personal) drop(ctx context.Context, room id.RoomID, known []store.MyPost, shown []forum.WebPost) error {
	for _, old := range known {
		if old.ID < shown[0].ID || slices.ContainsFunc(shown, func(s forum.WebPost) bool { return s.ID == old.ID }) {
			continue
		}
		if err := p.discard(ctx, room, old, ""); err != nil {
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

// invite lets a ghost into a room. After a restart the bridge no longer knows who is already
// there, and some homeservers refuse to invite a member: joining is what tells.
func (p *personal) invite(ctx context.Context, room id.RoomID, user id.UserID) error {
	err := p.as.BotIntent().EnsureInvited(ctx, room, user)
	if errors.Is(err, mautrix.MForbidden) {
		p.log.Debug("invitation refused, trying to join", "room", room, "error", err)
		return nil
	}
	return err
}

func (p *personal) show(ctx context.Context, owner string, self, fid int64, room id.RoomID, t forum.WebThread, post forum.WebPost, first bool) error {
	known, err := p.db.MyThread(ctx, owner, t.ID)
	if err != nil {
		return err
	}
	// The thread hangs from its oldest post: one older than all that is there starts anew.
	var root id.EventID
	if len(known) > 0 && known[0].ID < post.ID {
		root = id.EventID(known[0].EventID)
	}
	title := ""
	if root == "" {
		title = t.Title
	}
	msg := webContent(post, title)
	if root != "" {
		msg.RelatesTo = under(root, p.cfg.Matrix.FlatReplies)
	}
	// A message cut to fit must not be editable: the edit would cut the forum post too.
	whole := msg.Body == post.Text || msg.Body == title+"\n\n"+post.Text
	if !whole {
		self = 0
	}
	client, own, err := p.voice(ctx, owner, self, room, post)
	if err != nil {
		return err
	}
	gone, err := p.db.Value(ctx, generation(room, post.ID))
	if err != nil {
		return err
	}
	var content any = msg
	if own {
		content = marked(msg)
	}
	sent, err := client.SendMessageEvent(ctx, room, event.EventMessage, content,
		mautrix.ReqSendEvent{TransactionID: fmt.Sprintf("my_%s_%d_%s_%t_%s", room, post.ID, post.Hash, first, gone)})
	if err != nil {
		return p.skipTooLarge(fmt.Errorf("send: %w", err), post.ID)
	}
	if own {
		if err = p.db.SavePart(ctx, owner, sent.EventID.String(), post.ID, post.Text); err != nil {
			return err
		}
	}
	return p.db.SaveMyPost(ctx, store.MyPost{Owner: owner, ID: post.ID, ThreadID: t.ID, ForumID: fid,
		EventID: sent.EventID.String(), Hash: post.Hash, Own: own})
}

func (p *personal) amend(ctx context.Context, room id.RoomID, old store.MyPost, post forum.WebPost) error {
	// The opening message of a thread keeps its title line.
	title := ""
	if old.Own {
		known, err := p.db.MyThread(ctx, old.Owner, old.ThreadID)
		if err != nil {
			return err
		}
		if len(known) > 0 && known[0].ID == old.ID {
			first, _, err := p.message(ctx, room, id.EventID(old.EventID))
			if err != nil {
				return err
			}
			if first != nil {
				if line, _, more := strings.Cut(first.Body, "\n"); more {
					title = strings.TrimSpace(strings.TrimPrefix(line, topicPrefix))
				}
			}
		}
	}
	msg := webContent(post, title)
	msg.SetEdit(id.EventID(old.EventID))
	var client *mautrix.Client
	var content any = msg
	if old.Own {
		client, content = p.puppet(ctx, old.Owner), marked(msg)
	} else {
		intent, err := p.author(ctx, old.Owner, post)
		if err != nil {
			return err
		}
		client = intent.Client
	}
	if client == nil { // nobody else can edit a message of theirs: tried again next time
		return nil
	}
	sent, err := client.SendMessageEvent(ctx, room, event.EventMessage, content)
	if err != nil {
		return p.skipTooLarge(fmt.Errorf("send edit: %w", err), post.ID)
	}
	if old.Own {
		shown := post.Text
		if msg.NewContent == nil || (msg.NewContent.Body != post.Text && msg.NewContent.Body != title+"\n\n"+post.Text) {
			shown = "" // cut to fit: editing it would cut the post too
		}
		if err = p.db.SavePart(ctx, old.Owner, old.EventID, old.ID, shown); err != nil {
			return err
		}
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
		if _, echo := evt.Content.Raw[bridged]; echo {
			return
		}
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
			if !strings.HasPrefix(key, "forum:") && key != pmKey {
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
		err = p.route(ctx, session, q)
	}
	if errors.Is(err, forum.ErrLoggedOut) {
		return p.lost(ctx, owner, session)
	}
	return err
}

func (p *personal) write(ctx context.Context, s *forum.Session, q queued, fid int64) error {
	body, files, ok, err := p.outgoing(ctx, q)
	if err != nil || !ok {
		return err
	}
	owner := q.Sender.String()
	parent := q.Message.RelatesTo.GetThreadParent()
	if parent == "" {
		parent = q.Message.RelatesTo.GetReplyTo()
	}
	if parent == "" {
		if unasked(body, p.cfg.Matrix.FlatReplies) {
			p.notice(ctx, q.Room, q.ID, p.tr.T("flat_topic"))
			return nil
		}
		return p.open(ctx, s, q, fid, body, files)
	}
	if bang(body) {
		p.notice(ctx, q.Room, q.ID, p.tr.T("unknown_command"))
		return nil
	}
	// 5: a reply to anything that is not a post is said not to be published.
	post, err := p.answered(ctx, owner, parent)
	if err != nil {
		return err
	}
	if post == nil || post.ForumID != fid {
		p.notice(ctx, q.Room, q.ID, p.tr.T("not_published"))
		return nil
	}
	before, err := s.Thread(ctx, post.ThreadID, 0)
	if err != nil {
		return err
	}
	subject, err := s.FormSubject(ctx, fmt.Sprintf("newreply.php?tid=%d", post.ThreadID))
	if err != nil {
		return err
	}
	said, err := s.Reply(ctx, post.ThreadID, subject, body, files...)
	if err != nil {
		return unsure(err)
	}
	after, err := s.Thread(ctx, post.ThreadID, 0)
	if err != nil {
		return unsure(err)
	}
	var highest int64
	old := map[int64]forum.WebPost{}
	for _, b := range before.Posts {
		highest, old[b.ID] = max(highest, b.ID), b
	}
	for _, a := range after.Posts {
		if a.AuthorID != s.UserID() {
			continue
		}
		if a.ID > highest {
			if err = p.sentFiles(ctx, owner, a, nil); err != nil {
				return err
			}
			if err = p.db.SavePart(ctx, owner, q.ID.String(), a.ID, body); err != nil {
				return err
			}
			return p.db.SaveMyPost(ctx, store.MyPost{Owner: owner, ID: a.ID, ThreadID: post.ThreadID,
				ForumID: fid, EventID: q.ID.String(), Hash: a.Hash, FromMatrix: true})
		}
		// MyBB appended it to the previous post: remember the new text so it is not echoed.
		if was, seen := old[a.ID]; seen && (was.Hash != a.Hash || len(a.Files) > len(was.Files)) {
			if err = p.sentFiles(ctx, owner, a, was.Files); err != nil {
				return err
			}
			if err = p.db.SavePart(ctx, owner, q.ID.String(), a.ID, body); err != nil {
				return err
			}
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

// topic splits a message written outside a thread: its first line is the subject, the rest
// the text. "!topic" in front is accepted. An unknown command is refused, never published.
func topic(body string) (subject, message string, ok bool) {
	if rest, found := cutCommand(body, strings.TrimSpace(topicPrefix)); found {
		body = rest
	} else if bang(body) {
		return "", "", false
	}
	body = strings.TrimSpace(body)
	subject, message, _ = strings.Cut(body, "\n")
	subject, message = strings.TrimSpace(subject), strings.TrimSpace(message)
	if runes := []rune(subject); len(runes) > maxSubject {
		subject, message = strings.TrimSpace(string(runes[:maxSubject-1]))+"…", body
	}
	return subject, cmp.Or(message, subject), subject != ""
}

// open starts a new thread.
func (p *personal) open(ctx context.Context, s *forum.Session, q queued, fid int64, body string, files []forum.Upload) error {
	title, message, ok := topic(body)
	if !ok {
		p.notice(ctx, q.Room, "", p.tr.T("no_topic"))
		return nil
	}
	before, err := s.Threads(ctx, fid)
	if err != nil {
		return err
	}
	said, err := s.NewThread(ctx, fid, title, message, files...)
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
		if err = p.sentFiles(ctx, q.Sender.String(), page.Posts[0], nil); err != nil {
			return err
		}
		if err = p.db.SavePart(ctx, q.Sender.String(), q.ID.String(), page.Posts[0].ID, message); err != nil {
			return err
		}
		return p.db.SaveMyPost(ctx, store.MyPost{Owner: q.Sender.String(), ID: page.Posts[0].ID, ThreadID: t.ID,
			ForumID: fid, EventID: q.ID.String(), Hash: page.Posts[0].Hash, FromMatrix: true})
	}
	return outcome(said)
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
	target := q.Message.RelatesTo.GetReplaceID()
	post, said, err := p.mine(ctx, q, target)
	if err != nil || post == nil || q.Message.NewContent == nil {
		return err
	}
	// A text cut to fit must not replace a longer one.
	if len([]rune(q.Message.NewContent.Body)) > maxMessage {
		p.notice(ctx, q.Room, q.ID, p.tr.T("on_forum"))
		return nil
	}
	body, ok := text(q.Message.NewContent)
	if !ok {
		return nil
	}
	page, before, err := onPage(ctx, s, post.ID)
	if err != nil || before == nil {
		return cmp.Or(err, errUnsure)
	}
	// The first line of an opening message was its subject, not part of the text.
	if page.Number == 1 && page.Posts[0].ID == post.ID && post.EventID == target.String() {
		subject, message, ok := topic(body)
		if ok && post.Own { // only a first line still reading as the title is one
			old, _, err := p.message(ctx, q.Room, target)
			if err != nil {
				return err
			}
			ok = old != nil && strings.HasPrefix(old.Body, subject+"\n")
		}
		if ok {
			body = message
		}
	}
	if bang(body) {
		p.notice(ctx, q.Room, q.ID, p.tr.T("unknown_command"))
		return nil
	}
	form, err := s.FormMessage(ctx, post.ID)
	if err != nil {
		return err
	}
	if !whole(post, form, said, before.Hash == post.Hash, false) {
		return p.rewrite(ctx, s, q, post, target, form, said, body)
	}
	if err = p.edit(ctx, s, q, post, body); err != nil {
		return err
	}
	return p.db.SavePart(ctx, q.Sender.String(), target.String(), post.ID, body)
}

// edit replaces the text of a post on the forum and notes what became of it.
func (p *personal) edit(ctx context.Context, s *forum.Session, q queued, post *store.MyPost, body string) error {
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
	post, said, err := p.mine(ctx, q, q.Redacts)
	if err != nil || post == nil {
		return err
	}
	_, seen, err := onPage(ctx, s, post.ID)
	if err != nil || seen == nil {
		return cmp.Or(err, errUnsure)
	}
	form, err := s.FormMessage(ctx, post.ID)
	if err != nil {
		return err
	}
	if !whole(post, form, said, seen.Hash == post.Hash, true) {
		return p.rewrite(ctx, s, q, post, q.Redacts, form, said, "")
	}
	_, err = p.erase(ctx, s, q, post)
	return err
}

// erase deletes a post on the forum, then what showed it. It says whether it is gone.
func (p *personal) erase(ctx context.Context, s *forum.Session, q queued, post *store.MyPost) (bool, error) {
	page, seen, err := onPage(ctx, s, post.ID)
	if err != nil || seen == nil { // nothing can be concluded about a post we cannot see
		return false, cmp.Or(err, errUnsure)
	}
	// Deleting an opening post would take everyone's replies with it.
	if page.Number == 1 && page.Posts[0].ID == post.ID && len(page.Posts) > 1 {
		p.notice(ctx, q.Room, "", p.tr.T("keep_first"))
		return false, nil
	}
	said, err := s.Delete(ctx, post.ID)
	if err != nil {
		return false, unsure(err)
	}
	if _, still, err := onPage(ctx, s, post.ID); err != nil {
		return false, unsure(err)
	} else if still != nil {
		return false, outcome(said)
	}
	return true, p.discard(ctx, q.Room, *post, q.Redacts)
}
