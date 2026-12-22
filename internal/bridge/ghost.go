package bridge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/id"
)

const maxAvatar = 2 << 20

// ghost returns the Matrix account standing for a forum member, with an up to date profile.
func (b *Bridge) ghost(ctx context.Context, uid int64, postName string) (*appservice.IntentAPI, error) {
	intent := b.as.Intent(b.ghostID(uid))
	if err := intent.EnsureRegistered(ctx); err != nil {
		return nil, fmt.Errorf("register ghost %d: %w", uid, err)
	}
	name, avatar := postName, ""
	if uid != 0 && b.reader != nil {
		user, err := b.reader.User(ctx, uid)
		if err != nil {
			return nil, err
		}
		if user != nil {
			name, avatar = user.Name, user.Avatar
		}
	}
	oldName, oldAvatar, err := b.db.Ghost(ctx, uid)
	if err != nil || (oldName == name && oldAvatar == avatar) {
		return intent, err
	}
	if err = intent.SetDisplayName(ctx, name); err != nil {
		return nil, fmt.Errorf("name ghost %d: %w", uid, err)
	}
	if avatar != oldAvatar {
		// A broken picture must not hold messages back.
		if err = b.setAvatar(ctx, intent, avatar); err != nil {
			b.log.Warn("avatar not copied", "uid", uid, "error", err)
		}
	}
	return intent, b.db.SaveGhost(ctx, uid, name, avatar)
}

// localAvatar accepts only files the forum itself hosts, never an arbitrary remote address.
func localAvatar(forumURL, avatar string) (string, bool) {
	rest, ok := strings.CutPrefix(avatar, "./")
	if !ok || !strings.HasPrefix(rest, "uploads/") || strings.Contains(rest, "..") {
		return "", false
	}
	target, err := url.JoinPath(forumURL, strings.SplitN(rest, "?", 2)[0])
	return target, err == nil
}

func (b *Bridge) setAvatar(ctx context.Context, intent *appservice.IntentAPI, avatar string) error {
	target, ok := localAvatar(b.cfg.MyBB.URL, avatar)
	if !ok {
		return nil
	}
	uri, err := b.copyPicture(ctx, intent, target)
	if err != nil {
		return err
	}
	return intent.SetAvatarURL(ctx, uri)
}

// copyPicture uploads an image served by the forum, without following redirects.
func (b *Bridge) copyPicture(ctx context.Context, intent *appservice.IntentAPI, target string) (id.ContentURI, error) {
	none := id.ContentURI{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return none, err
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	res, err := client.Do(req)
	if err != nil {
		return none, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAvatar+1))
	if err != nil {
		return none, err
	}
	kind := http.DetectContentType(data)
	if res.StatusCode != http.StatusOK || len(data) > maxAvatar || !strings.HasPrefix(kind, "image/") {
		return none, fmt.Errorf("not a usable picture (HTTP %d, %s)", res.StatusCode, kind)
	}
	uploaded, err := intent.UploadMedia(ctx, mautrix.ReqUploadMedia{ContentBytes: data, ContentType: kind})
	if err != nil {
		return none, err
	}
	return uploaded.ContentURI, nil
}
