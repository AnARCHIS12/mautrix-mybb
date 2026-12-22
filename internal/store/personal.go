package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Everything here belongs to one Matrix account: what one person sees of the forum is
// never shared with another.

type MyPost struct {
	Owner                 string
	ID, ThreadID, ForumID int64
	EventID, Hash         string
	FromMatrix            bool
	Edits                 string
	// Merged posts hold several messages: changing one from Matrix would destroy the others.
	Merged bool
}

const myColumns = `owner, pid, tid, fid, event_id, hash, from_matrix, edits, merged`

func (s *Store) MyRoom(ctx context.Context, owner, key string) (room string, err error) {
	_, err = s.one(ctx, `SELECT room_id FROM my_rooms WHERE owner=$1 AND key=$2`, []any{owner, key}, &room)
	return
}

// MyRoomKey says what a room of this person is, or nothing if it is not theirs.
func (s *Store) MyRoomKey(ctx context.Context, owner, room string) (key string, err error) {
	_, err = s.one(ctx, `SELECT key FROM my_rooms WHERE owner=$1 AND room_id=$2`, []any{owner, room}, &key)
	return
}

func (s *Store) SaveMyRoom(ctx context.Context, owner, key, room string) error {
	return s.exec(ctx, `INSERT INTO my_rooms VALUES ($1,$2,$3)`, owner, key, room)
}

func (s *Store) SaveMyPost(ctx context.Context, p MyPost) error {
	return s.exec(ctx, `INSERT INTO my_posts (`+myColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (owner, pid) DO UPDATE SET tid=$3, fid=$4, event_id=$5, hash=$6, from_matrix=$7, edits=$8, merged=$9`,
		p.Owner, p.ID, p.ThreadID, p.ForumID, p.EventID, p.Hash, p.FromMatrix, p.Edits, p.Merged)
}

func (s *Store) myPosts(ctx context.Context, where string, args ...any) ([]MyPost, error) {
	rows, err := s.db.Query(ctx, `SELECT `+myColumns+` FROM my_posts WHERE `+where+` ORDER BY pid`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MyPost])
}

// MyThread lists the posts of a thread already in this person's rooms.
func (s *Store) MyThread(ctx context.Context, owner string, tid int64) ([]MyPost, error) {
	return s.myPosts(ctx, `owner=$1 AND tid=$2`, owner, tid)
}

func (s *Store) MyPostByEvent(ctx context.Context, owner, event string) (*MyPost, error) {
	list, err := s.myPosts(ctx, `owner=$1 AND event_id=$2`, owner, event)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) DeleteMyPost(ctx context.Context, owner string, pid int64) error {
	return s.exec(ctx, `DELETE FROM my_posts WHERE owner=$1 AND pid=$2`, owner, pid)
}

func (s *Store) ThreadMark(ctx context.Context, owner string, tid int64) (mark string, known bool, err error) {
	known, err = s.one(ctx, `SELECT mark FROM my_threads WHERE owner=$1 AND tid=$2`, []any{owner, tid}, &mark)
	return
}

func (s *Store) SaveThreadMark(ctx context.Context, owner string, tid int64, mark string) error {
	return s.exec(ctx, `INSERT INTO my_threads VALUES ($1,$2,$3)
		ON CONFLICT (owner, tid) DO UPDATE SET mark=$3`, owner, tid, mark)
}

// Forget drops everything known about what one person saw, and what they had queued.
func (s *Store) Forget(ctx context.Context, owner string) error {
	for _, query := range []string{
		`DELETE FROM queue WHERE room IN (SELECT room_id FROM my_rooms WHERE owner=$1)`,
		`DELETE FROM my_posts WHERE owner=$1`,
		`DELETE FROM my_threads WHERE owner=$1`,
		`DELETE FROM my_rooms WHERE owner=$1`,
	} {
		if err := s.exec(ctx, query, owner); err != nil {
			return err
		}
	}
	return nil
}

// Owners are the accounts currently linked to the forum.
func (s *Store) Owners(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT mxid FROM links ORDER BY mxid`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
