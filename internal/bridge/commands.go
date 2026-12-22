package bridge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/config"
	"mautrix-mybb/internal/format"
	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

const commandPrefix = "!mybb"

// loginDelay slows down password guessing through the bot.
const loginDelay = 10 * time.Second

// squeeze drops every space and invisible character. Looking for the command in this form
// leaves no way to hide one between two letters, at the price of a few false alarms.
func squeeze(text string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text))
}

func isLogin(text string) bool { return strings.Contains(squeeze(text), commandPrefix+"login") }

// texts are every place a message carries what was typed.
func texts(msg *event.MessageEventContent) []string {
	out := []string{format.FromMatrix(msg.Body, msg.RelatesTo.GetReplyTo() != "")}
	if msg.NewContent != nil {
		out = append(out, strings.TrimSpace(msg.NewContent.Body))
	}
	return out
}

// isCommand errs on the side of caution: anything that looks like a login, in any case,
// reply or edit, must never reach the forum.
func isCommand(msg *event.MessageEventContent) bool {
	return slices.ContainsFunc(texts(msg), func(text string) bool {
		fields := strings.Fields(text)
		return isLogin(text) || (len(fields) > 0 && strings.EqualFold(fields[0], commandPrefix))
	})
}

// invited accepts invitations to private chats with the bot.
func (b *Bridge) invited(ctx context.Context, evt *event.Event) {
	if evt.GetStateKey() != b.as.BotMXID().String() || !b.allowed(evt.Sender) ||
		evt.Content.AsMember().Membership != event.MembershipInvite {
		return
	}
	if _, err := b.as.BotIntent().JoinRoomByID(ctx, evt.RoomID); err != nil {
		b.log.Warn("invitation not accepted", "room", evt.RoomID, "error", err)
	}
}

// private is a room with nobody but the bot and the person, outside the forum.
func (b *Bridge) private(ctx context.Context, room id.RoomID) (bool, error) {
	key, _, err := b.db.RoomKey(ctx, room.String())
	if err != nil || key != "" {
		return false, err
	}
	members, err := b.as.BotClient().JoinedMembers(ctx, room)
	if err != nil {
		return false, err
	}
	return len(members.Joined) == 2, nil
}

func (b *Bridge) command(ctx context.Context, evt *event.Event) {
	msg := evt.Content.AsMessage()
	typed := texts(msg)[0]
	fields := strings.Fields(typed)
	verb := ""
	if len(fields) > 1 {
		verb = strings.ToLower(fields[1])
	}
	// A password must not stay in the history, wherever it was typed.
	if slices.ContainsFunc(texts(msg), isLogin) {
		if _, err := b.as.BotIntent().RedactEvent(ctx, evt.RoomID, evt.ID); err != nil {
			b.log.Warn("login message not redacted", "room", evt.RoomID, "error", err)
			b.notice(ctx, evt.RoomID, "", b.tr.T("not_redacted"))
		}
	}
	alone, err := b.private(ctx, evt.RoomID)
	if err != nil {
		b.log.Warn("command ignored", "room", evt.RoomID, "error", err)
		return
	}
	if !alone {
		b.notice(ctx, evt.RoomID, "", b.tr.T("private"))
		return
	}
	switch {
	case verb == "login" && len(fields) >= 4 && msg.NewContent == nil:
		// The password is everything after the user name, spaces included.
		_, rest, _ := strings.Cut(typed, fields[1])
		_, rest, _ = strings.Cut(rest, fields[2])
		b.startLogin(ctx, evt, fields[2], strings.TrimSpace(rest))
	case verb == "logout":
		if err := b.db.DeleteLink(ctx, evt.Sender.String()); err != nil {
			b.log.Error("unlink failed", "error", err)
			return
		}
		b.notice(ctx, evt.RoomID, "", b.tr.T("unlinked"))
	default:
		b.notice(ctx, evt.RoomID, "", b.tr.T("help"))
	}
}

// startLogin answers in the background, so that a slow forum does not delay other events.
func (b *Bridge) startLogin(ctx context.Context, evt *event.Event, username, password string) {
	if last, ok := b.lastLogin[evt.Sender]; ok && time.Since(last) < loginDelay {
		b.notice(ctx, evt.RoomID, "", b.tr.T("login_error", "…"))
		return
	}
	b.lastLogin[evt.Sender] = time.Now()
	go func() { b.notice(ctx, evt.RoomID, "", b.login(ctx, evt.Sender, username, password)) }()
}

// encrypted explains why the bot stays silent in an encrypted private chat.
func (b *Bridge) encrypted(ctx context.Context, evt *event.Event) {
	if !b.allowed(evt.Sender) {
		return
	}
	if alone, err := b.private(ctx, evt.RoomID); err == nil && alone {
		b.notice(ctx, evt.RoomID, "", b.tr.T("no_encryption"))
	}
}

func (b *Bridge) login(ctx context.Context, user id.UserID, username, password string) string {
	session, err := forum.NewSession(b.cfg.MyBB.URL, "")
	if err == nil {
		err = session.Login(ctx, username, password)
	}
	if err == nil {
		err = b.keep(ctx, store.Link{MXID: user.String(), Username: username,
			Token: b.sealer.seal(session.Token(), user.String())}, session.UserID())
	}
	if err != nil {
		var refused *forum.Refusal
		if errors.As(err, &refused) {
			return b.tr.T("login_error", refused.Reason)
		}
		b.log.Error("login failed", "error", err)
		return b.tr.T("login_error", "?")
	}
	if b.cfg.Mode == config.ModePersonal {
		return b.tr.T("linked_personal")
	}
	return b.tr.T("linked")
}
