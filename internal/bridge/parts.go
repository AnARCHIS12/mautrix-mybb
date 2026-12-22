package bridge

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

// joint is what MyBB puts between the messages it joins in one post.
const joint = "\n[hr]\n"

// splice replaces, in a joined post, the part holding said, or removes it when body is empty.
func splice(message, said, body string) (string, bool) {
	parts := strings.Split(plain(message), joint)
	i := slices.IndexFunc(parts, func(part string) bool { return plain(part) == plain(said) })
	if i < 0 || plain(said) == "" || len(parts) < 2 {
		return "", false
	}
	if body == "" {
		parts = slices.Delete(parts, i, i+1)
	} else {
		parts[i] = body
	}
	return strings.Join(parts, joint), true
}

// plain normalises line ends and surrounding space, as the forum's forms do not keep them.
func plain(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// whole says whether a post on the forum holds nothing but what one Matrix message shows, so
// that it can be overwritten or deleted as a whole. form is the source of the post, said the
// text noted for the message, and unchanged tells that the post is as last seen.
func whole(post *store.MyPost, form, said string, unchanged, deleting bool) bool {
	switch {
	case said != "" && plain(form) == plain(said):
		return true // no markup, no joined text, nothing written since
	case post.Merged || !unchanged:
		return false
	case post.FromMatrix:
		return true
	default:
		// Deleting loses no formatting the person cannot see, rewriting would.
		return deleting && !strings.Contains(plain(form), joint)
	}
}

// mine finds the post a Matrix message of this room wrote, and the text it put there.
func (p *personal) mine(ctx context.Context, q queued, target id.EventID) (*store.MyPost, string, error) {
	owner := q.Sender.String()
	pid, said, err := p.db.Part(ctx, owner, target.String())
	if err != nil {
		return nil, "", err
	}
	var post *store.MyPost
	if pid != 0 {
		post, err = p.db.MyPost(ctx, owner, pid)
	} else if post, err = p.db.MyPostByEvent(ctx, owner, target.String()); post != nil && !post.FromMatrix && !post.Own {
		post = nil
	}
	if err != nil || post == nil {
		return nil, "", err
	}
	key, err := p.db.MyRoomKey(ctx, owner, q.Room.String())
	if err != nil || key != fmt.Sprintf("forum:%d", post.ForumID) {
		return nil, "", err
	}
	// Messages from before their text was noted still hold it, unless deleted.
	if said == "" && post.Merged {
		msg, _, err := p.message(ctx, q.Room, target)
		if err != nil {
			return nil, "", err
		}
		if msg != nil {
			said = msg.Body
		}
	}
	return post, said, nil
}

// rewrite changes or removes one message of a joined post, leaving the others as they are.
func (p *personal) rewrite(ctx context.Context, s *forum.Session, q queued, post *store.MyPost, target id.EventID, message, said, body string) error {
	next, ok := splice(message, said, body)
	if !ok {
		p.notice(ctx, q.Room, "", p.tr.T("on_forum"))
		return nil
	}
	post.Merged = true // what is left is not this message's to overwrite
	if err := p.edit(ctx, s, q, post, next); err != nil {
		return err
	}
	owner := q.Sender.String()
	if body != "" {
		return p.db.SavePart(ctx, owner, target.String(), post.ID, body)
	}
	other, err := p.db.DropPart(ctx, owner, target.String(), post.ID)
	if err != nil {
		return err
	}
	if post.EventID == target.String() {
		post.EventID = cmp.Or(other, post.EventID)
	}
	return p.db.SaveMyPost(ctx, *post)
}
