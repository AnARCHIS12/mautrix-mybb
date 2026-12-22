package bridge

import (
	"context"
	"fmt"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

const rootKey = "root"

func forumKey(f forum.Forum) string {
	if f.Category {
		return fmt.Sprintf("category:%d", f.ID)
	}
	return fmt.Sprintf("forum:%d", f.ID)
}

// spaceFor finds the Space a forum is listed in: its closest category, else the root.
func spaceFor(f forum.Forum, byID map[int64]forum.Forum) string {
	for parent, ok := byID[f.ParentID]; ok; parent, ok = byID[parent.ParentID] {
		if parent.Category {
			return forumKey(parent)
		}
	}
	return rootKey
}

// syncStructure creates and renames Spaces and rooms, and closes those guests may no longer read.
func (b *Bridge) syncStructure(ctx context.Context, forums []forum.Forum) (map[int64]store.Room, error) {
	rooms, err := b.db.Rooms(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]forum.Forum, len(forums))
	for _, f := range forums {
		byID[f.ID] = f
	}
	seen := map[string]bool{rootKey: true}
	if _, err = b.ensureRoom(ctx, rooms, store.Room{Key: rootKey, Name: b.tr.T("root")}, true); err != nil {
		return nil, err
	}
	out := map[int64]store.Room{}
	// Categories first, so that every parent Space exists before its children.
	for _, categories := range []bool{true, false} {
		for _, f := range forums {
			if f.Category != categories {
				continue
			}
			want := store.Room{Key: forumKey(f), Name: f.Name, Topic: f.Topic, Parent: spaceFor(f, byID)}
			if rooms[want.Parent].ID == "" {
				want.Parent = rootKey
			}
			room, err := b.ensureRoom(ctx, rooms, want, f.Category)
			if err != nil {
				return nil, fmt.Errorf("forum %d: %w", f.ID, err)
			}
			seen[want.Key] = true
			if !f.Category {
				out[f.ID] = room
			}
		}
	}
	return out, b.hideRooms(ctx, rooms, seen)
}

func (b *Bridge) ensureRoom(ctx context.Context, rooms map[string]store.Room, want store.Room, space bool) (store.Room, error) {
	want.Visible = true
	have, exists := rooms[want.Key]
	if !exists {
		roomID, err := b.createRoom(ctx, want, space)
		if err != nil {
			return want, fmt.Errorf("create room: %w", err)
		}
		want.ID = roomID.String()
	} else {
		want.ID = have.ID
		if err := b.updateRoom(ctx, have, want); err != nil {
			return want, fmt.Errorf("update room: %w", err)
		}
	}
	if want.Parent != "" && (!exists || have.Parent != want.Parent || !have.Visible) {
		if err := b.attach(ctx, rooms[want.Parent].ID, want.ID, true); err != nil {
			return want, fmt.Errorf("add to space: %w", err)
		}
		if exists && have.Parent != want.Parent {
			if err := b.attach(ctx, rooms[have.Parent].ID, want.ID, false); err != nil {
				return want, fmt.Errorf("remove from old space: %w", err)
			}
		}
	}
	rooms[want.Key] = want
	return want, b.db.SaveRoom(ctx, want)
}

func (b *Bridge) createRoom(ctx context.Context, r store.Room, space bool) (id.RoomID, error) {
	// The creator is left to the homeserver: recent room versions forbid listing it.
	levels := &event.PowerLevelsEventContent{}
	req := &mautrix.ReqCreateRoom{
		Name: r.Name, Topic: r.Topic, Preset: "public_chat", PowerLevelOverride: levels,
		CreationContent: map[string]any{"m.federate": b.cfg.Matrix.Federate},
	}
	if space {
		req.CreationContent["type"] = event.RoomTypeSpace
		// Nobody but the bridge writes in a Space.
		levels.EventsDefault = 50
	}
	if r.Key == rootKey {
		req.RoomAliasName = ghostPrefix + "forum"
		for _, user := range b.cfg.Matrix.Invite {
			req.Invite = append(req.Invite, id.UserID(user))
		}
	}
	resp, err := b.as.BotIntent().CreateRoom(ctx, req)
	if err == nil {
		return resp.RoomID, nil
	}
	// The root room survives a lost database: find it again through its alias.
	if r.Key == rootKey && strings.Contains(err.Error(), "M_ROOM_IN_USE") {
		alias := id.NewRoomAlias(req.RoomAliasName, b.cfg.Matrix.Domain)
		found, resolveErr := b.as.BotClient().ResolveAlias(ctx, alias)
		if resolveErr == nil {
			return found.RoomID, nil
		}
	}
	return "", err
}

func (b *Bridge) updateRoom(ctx context.Context, have, want store.Room) error {
	bot, roomID := b.as.BotIntent(), id.RoomID(want.ID)
	if have.Name != want.Name {
		if _, err := bot.SetRoomName(ctx, roomID, want.Name); err != nil {
			return err
		}
	}
	if have.Topic != want.Topic {
		if _, err := bot.SetRoomTopic(ctx, roomID, want.Topic); err != nil {
			return err
		}
	}
	if !have.Visible {
		return b.setJoinRule(ctx, roomID, event.JoinRulePublic)
	}
	return nil
}

func (b *Bridge) attach(ctx context.Context, spaceID, childID string, present bool) error {
	if spaceID == "" {
		return nil
	}
	content := &event.SpaceChildEventContent{}
	if present {
		content.Via = []string{b.cfg.Matrix.Domain}
	}
	_, err := b.as.BotIntent().SendStateEvent(ctx, id.RoomID(spaceID), event.StateSpaceChild, childID, content)
	return err
}

func (b *Bridge) setJoinRule(ctx context.Context, roomID id.RoomID, rule event.JoinRule) error {
	_, err := b.as.BotIntent().SendStateEvent(ctx, roomID, event.StateJoinRules, "",
		&event.JoinRulesEventContent{JoinRule: rule})
	return err
}

// hideRooms stops new people from entering rooms whose forum became private or disappeared.
func (b *Bridge) hideRooms(ctx context.Context, rooms map[string]store.Room, seen map[string]bool) error {
	for key, room := range rooms {
		if seen[key] || !room.Visible {
			continue
		}
		if err := b.setJoinRule(ctx, id.RoomID(room.ID), event.JoinRuleInvite); err != nil {
			return err
		}
		if err := b.attach(ctx, rooms[room.Parent].ID, room.ID, false); err != nil {
			return err
		}
		room.Visible = false
		if err := b.db.SaveRoom(ctx, room); err != nil {
			return err
		}
	}
	return nil
}
