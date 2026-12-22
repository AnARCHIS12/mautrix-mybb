package bridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"path"
	"slices"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

// fileTries bounds how often a file that fails is fetched again.
const fileTries = 3

// showFiles carries the attachments of a post that are not in the room yet.
func (p *personal) showFiles(ctx context.Context, s *forum.Session, owner string, room id.RoomID, tid int64, post forum.WebPost) (failed error) {
	for _, aid := range post.Files {
		done, err := p.db.HasFile(ctx, owner, aid)
		if err != nil || done {
			if err != nil {
				return err
			}
			continue
		}
		file, err := s.Attachment(ctx, aid)
		if errors.Is(err, forum.ErrNoFile) {
			p.log.Warn("attachment not available to this account", "aid", aid)
			if err = p.db.SaveFile(ctx, owner, aid, post.ID, ""); err != nil {
				return err
			}
			continue
		}
		var sent id.EventID
		if err == nil {
			sent, err = p.sendFile(ctx, owner, s.UserID(), room, tid, post, aid, file)
		}
		if err != nil && !errors.Is(err, mautrix.MTooLarge) {
			key := fmt.Sprintf("%s|%d", owner, aid)
			if p.tries[key]++; p.tries[key] < fileTries || ctx.Err() != nil {
				failed = errors.Join(failed, fmt.Errorf("attachment %d: %w", aid, err))
				continue
			}
			p.log.Warn("attachment given up", "aid", aid, "error", err)
		}
		if err = p.db.SaveFile(ctx, owner, aid, post.ID, sent.String()); err != nil {
			return err
		}
	}
	return failed
}

func (p *personal) sendFile(ctx context.Context, owner string, self int64, room id.RoomID, tid int64, post forum.WebPost, aid int64, file forum.Upload) (id.EventID, error) {
	client, own, err := p.voice(ctx, owner, self, room, post)
	if err != nil {
		return "", err
	}
	uploaded, err := client.UploadMedia(ctx, mautrix.ReqUploadMedia{ContentBytes: file.Data, ContentType: file.Type, FileName: file.Name})
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	msg := &event.MessageEventContent{MsgType: event.MsgFile, Body: file.Name, URL: uploaded.ContentURI.CUString(),
		Info: &event.FileInfo{MimeType: file.Type, Size: len(file.Data)}}
	// Only formats a client shows without running anything inside them are shown inline.
	switch {
	case slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, file.Type):
		msg.MsgType = event.MsgImage
	case strings.HasPrefix(file.Type, "video/"):
		msg.MsgType = event.MsgVideo
	case strings.HasPrefix(file.Type, "audio/"):
		msg.MsgType = event.MsgAudio
	}
	root, err := p.root(ctx, owner, tid)
	if err != nil {
		return "", err
	}
	if root != "" {
		msg.RelatesTo = (&event.RelatesTo{}).SetThread(root, root)
	}
	gone, err := p.db.Value(ctx, generation(room, post.ID))
	if err != nil {
		return "", err
	}
	var content any = msg
	if own {
		content = marked(msg)
	}
	sent, err := client.SendMessageEvent(ctx, room, event.EventMessage, content,
		mautrix.ReqSendEvent{TransactionID: fmt.Sprintf("myfile_%s_%d_%s", room, aid, gone)})
	if err != nil {
		return "", fmt.Errorf("send: %w", err)
	}
	return sent.EventID, nil
}

// sentFiles notes the attachments a message from Matrix produced, so that they do not come back.
func (p *personal) sentFiles(ctx context.Context, owner string, post forum.WebPost, already []int64) error {
	for _, aid := range post.Files {
		if !slices.Contains(already, aid) {
			if err := p.db.SaveFile(ctx, owner, aid, post.ID, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// outgoing turns a Matrix message into what the forum's form takes. It says no, after
// telling the person why, for what cannot be sent.
func (p *personal) outgoing(ctx context.Context, q queued) (string, []forum.Upload, bool, error) {
	msg := q.Message
	switch msg.MsgType {
	case event.MsgImage, event.MsgFile, event.MsgVideo, event.MsgAudio:
	default:
		body, ok := text(msg)
		if !ok {
			p.notice(ctx, q.Room, "", p.tr.T("no_media"))
		}
		return body, nil, ok, nil
	}
	uri, err := msg.URL.Parse()
	if err != nil || uri.IsEmpty() {
		p.notice(ctx, q.Room, "", p.tr.T("no_media"))
		return "", nil, false, nil
	}
	res, err := p.as.BotIntent().Download(ctx, uri)
	if err != nil {
		return "", nil, false, &forum.Refusal{Reason: p.tr.T("no_media")}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, forum.MaxFile+1))
	if err != nil || len(data) == 0 || len(data) > forum.MaxFile {
		p.notice(ctx, q.Room, "", p.tr.T("file_too_large", forum.MaxFile>>20))
		return "", nil, false, nil
	}
	name := path.Base(strings.ReplaceAll(cmp.Or(msg.FileName, msg.Body, "file"), "\\", "/"))
	kind := "application/octet-stream"
	if msg.Info != nil {
		if parsed, _, err := mime.ParseMediaType(msg.Info.MimeType); err == nil {
			kind = parsed
		}
	}
	// With a separate file name, the body is the caption; otherwise the name stands in.
	caption := name
	if msg.FileName != "" && msg.Body != msg.FileName {
		copied := *msg
		copied.MsgType = event.MsgText
		if written, ok := text(&copied); ok {
			caption = written
		}
	}
	return caption, []forum.Upload{{Name: name, Type: kind, Data: data}}, true, nil
}

func (p *personal) postByEvent(ctx context.Context, owner string, event id.EventID) (*store.MyPost, error) {
	post, err := p.db.MyPostByEvent(ctx, owner, event.String())
	if err != nil || post != nil {
		return post, err
	}
	return p.db.PostByFile(ctx, owner, event.String())
}

// discard redacts everything that showed a post which is gone, then forgets it. Nothing is
// forgotten while a redaction fails, so that it is tried again.
func (p *personal) discard(ctx context.Context, room id.RoomID, post store.MyPost, gone id.EventID) error {
	files, err := p.db.FileEvents(ctx, post.Owner, post.ID)
	if err != nil {
		return err
	}
	parts, err := p.db.PartEvents(ctx, post.Owner, post.ID)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, target := range append(append(append(files, strings.Fields(post.Edits)...), parts...), post.EventID) {
		if seen[target] {
			continue
		}
		seen[target] = true
		if target == gone.String() {
			continue
		}
		if _, err = p.as.BotIntent().RedactEvent(ctx, room, id.EventID(target),
			mautrix.ReqRedact{TxnID: "mybb_gone_" + target}); err != nil {
			return fmt.Errorf("redact: %w", err)
		}
	}
	// A post restored later must not reuse the transaction of the redacted event.
	if err = p.db.SetValue(ctx, generation(room, post.ID), post.EventID); err != nil {
		return err
	}
	if err = p.db.DeleteFiles(ctx, post.Owner, post.ID); err != nil {
		return err
	}
	if err = p.db.DropParts(ctx, post.Owner, post.ID); err != nil {
		return err
	}
	return p.db.DeleteMyPost(ctx, post.Owner, post.ID)
}
