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
	"mautrix-mybb/internal/store"
)

const (
	pmKey  = "pm"
	inbox  = 1
	outbox = 2
)

// syncPMs shows the private messages of the first inbox page in a room of their own.
func (p *personal) syncPMs(ctx context.Context, owner, space string) error {
	var list []forum.PM
	err := p.locked(ctx, owner, func(s *forum.Session) (err error) {
		list, err = s.Folder(ctx, inbox)
		return err
	})
	var refused *forum.Refusal
	if errors.As(err, &refused) { // this account has no private messages
		return nil
	}
	if err != nil {
		return err
	}
	var failed error
	for _, pm := range list { // one that cannot be shown does not hold the others back
		err = p.locked(ctx, owner, func(s *forum.Session) error { return p.showPM(ctx, s, owner, space, pm) })
		if errors.Is(err, forum.ErrLoggedOut) || errors.Is(err, errRelinked) || ctx.Err() != nil {
			return err
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

func (p *personal) showPM(ctx context.Context, s *forum.Session, owner, space string, pm forum.PM) error {
	if done, err := p.db.HasPM(ctx, owner, pm.ID); err != nil || done {
		return err
	}
	room, err := p.room(ctx, owner, pmKey, p.tr.T("pm_room"), space)
	if err != nil {
		return err
	}
	post, err := s.ReadPM(ctx, pm.ID)
	if err != nil {
		return err
	}
	intent, err := p.author(ctx, owner, *post)
	if err != nil {
		return err
	}
	if err = p.as.BotIntent().EnsureInvited(ctx, id.RoomID(room), intent.UserID); err != nil {
		return fmt.Errorf("invite sender: %w", err)
	}
	if err = intent.EnsureJoined(ctx, id.RoomID(room)); err != nil {
		return fmt.Errorf("join room: %w", err)
	}
	sent, err := intent.SendMessageEvent(ctx, id.RoomID(room), event.EventMessage, webContent(*post, pm.Subject),
		mautrix.ReqSendEvent{TransactionID: fmt.Sprintf("mypm_%s_%d", room, pm.ID)})
	if err != nil {
		return p.skipTooLarge(fmt.Errorf("send: %w", err), pm.ID)
	}
	return p.db.SavePM(ctx, owner, store.PM{ID: pm.ID, Event: sent.EventID.String(), Sender: post.Author, Subject: pm.Subject})
}

// writePM answers a message by replying to it, or writes a new one with "!pm".
func (p *personal) writePM(ctx context.Context, s *forum.Session, q queued) error {
	body, ok := text(q.Message)
	if !ok {
		p.notice(ctx, q.Room, "", p.tr.T("no_media"))
		return nil
	}
	var to, subject string
	if rest, found := cutCommand(body, "!pm"); found {
		head, message, _ := strings.Cut(rest, "\n")
		to, subject, _ = strings.Cut(head, "|")
		body = message
	} else if bang(body) {
		p.notice(ctx, q.Room, q.ID, p.tr.T("unknown_command"))
		return nil
	} else if target := q.Message.RelatesTo.GetReplyTo(); target != "" {
		known, err := p.db.PMByEvent(ctx, q.Sender.String(), target.String())
		if err != nil {
			return err
		}
		if known != nil {
			to, subject = known.Sender, known.Subject
			if !strings.HasPrefix(strings.ToLower(subject), "re:") {
				subject = "Re: " + subject
			}
		}
	}
	to, subject, body = strings.TrimSpace(to), strings.TrimSpace(subject), strings.TrimSpace(body)
	// One recipient at a time, so that a reply never spreads further than intended.
	if to == "" || subject == "" || body == "" || strings.Contains(to, ",") {
		p.notice(ctx, q.Room, "", p.tr.T("pm_usage"))
		return nil
	}
	before, err := s.Folder(ctx, outbox)
	if err != nil {
		return err
	}
	said, err := s.SendPM(ctx, to, subject, body)
	if err != nil {
		return unsure(err)
	}
	after, err := s.Folder(ctx, outbox)
	if err != nil {
		return unsure(err)
	}
	if !slices.ContainsFunc(after, func(m forum.PM) bool {
		return !slices.ContainsFunc(before, func(b forum.PM) bool { return b.ID == m.ID })
	}) {
		return outcome(said)
	}
	p.notice(ctx, q.Room, "", p.tr.T("pm_sent", to))
	return nil
}
