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
	// Own posts were written on the forum and are shown under the person's own Matrix account.
	Own bool
}

const myColumns = `owner, pid, tid, fid, event_id, hash, from_matrix, edits, merged, own`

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
	return s.exec(ctx, `INSERT INTO my_posts (`+myColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (owner, pid) DO UPDATE SET tid=$3, fid=$4, event_id=$5, hash=$6, from_matrix=$7, edits=$8, merged=$9, own=$10`,
		p.Owner, p.ID, p.ThreadID, p.ForumID, p.EventID, p.Hash, p.FromMatrix, p.Edits, p.Merged, p.Own)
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
		`DELETE FROM my_files WHERE owner=$1`,
		`DELETE FROM my_parts WHERE owner=$1`,
		`DELETE FROM my_pms WHERE owner=$1`,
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

// HasFile says whether an attachment is already in this person's rooms.
func (s *Store) HasFile(ctx context.Context, owner string, aid int64) (bool, error) {
	var pid int64
	return s.one(ctx, `SELECT pid FROM my_files WHERE owner=$1 AND aid=$2`, []any{owner, aid}, &pid)
}

// SaveFile records an attachment. An empty event means there is nothing to remove later.
func (s *Store) SaveFile(ctx context.Context, owner string, aid, pid int64, event string) error {
	return s.exec(ctx, `INSERT INTO my_files VALUES ($1,$2,$3,$4) ON CONFLICT (owner, aid) DO NOTHING`, owner, aid, pid, event)
}

// FileEvents are the events that showed the attachments of a post.
func (s *Store) FileEvents(ctx context.Context, owner string, pid int64) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT event_id FROM my_files WHERE owner=$1 AND pid=$2 AND event_id<>''`, owner, pid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// PM is a private message shown in a person's room.
type PM struct {
	ID                     int64
	Event, Sender, Subject string
}

func (s *Store) SavePM(ctx context.Context, owner string, m PM) error {
	return s.exec(ctx, `INSERT INTO my_pms VALUES ($1,$2,$3,$4,$5) ON CONFLICT (owner, pmid) DO NOTHING`,
		owner, m.ID, m.Event, m.Sender, m.Subject)
}

func (s *Store) HasPM(ctx context.Context, owner string, pmid int64) (bool, error) {
	var found int64
	return s.one(ctx, `SELECT pmid FROM my_pms WHERE owner=$1 AND pmid=$2`, []any{owner, pmid}, &found)
}

func (s *Store) PMByEvent(ctx context.Context, owner, event string) (*PM, error) {
	m := &PM{Event: event}
	found, err := s.one(ctx, `SELECT pmid, sender, subject FROM my_pms WHERE owner=$1 AND event_id=$2`,
		[]any{owner, event}, &m.ID, &m.Sender, &m.Subject)
	if !found {
		return nil, err
	}
	return m, err
}

func (s *Store) DeleteFiles(ctx context.Context, owner string, pid int64) error {
	return s.exec(ctx, `DELETE FROM my_files WHERE owner=$1 AND pid=$2`, owner, pid)
}

// PostByFile is the post whose attachment an event shows, or nil.
func (s *Store) PostByFile(ctx context.Context, owner, event string) (*MyPost, error) {
	list, err := s.myPosts(ctx, `owner=$1 AND pid IN (SELECT pid FROM my_files WHERE owner=$1 AND event_id=$2)`, owner, event)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// MyThreads lists the threads of which this person's rooms hold a post.
func (s *Store) MyThreads(ctx context.Context, owner string) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT DISTINCT tid FROM my_posts WHERE owner=$1 ORDER BY tid`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// DropFailedFiles forgets the attachments of a post that never reached the room.
func (s *Store) DropFailedFiles(ctx context.Context, owner string, pid int64) error {
	return s.exec(ctx, `DELETE FROM my_files WHERE owner=$1 AND pid=$2 AND event_id=''`, owner, pid)
}

func (s *Store) DropThreadMark(ctx context.Context, owner string, tid int64) error {
	return s.exec(ctx, `DELETE FROM my_threads WHERE owner=$1 AND tid=$2`, owner, tid)
}

// MyPost is one post of this person's rooms, or nil.
func (s *Store) MyPost(ctx context.Context, owner string, pid int64) (*MyPost, error) {
	list, err := s.myPosts(ctx, `owner=$1 AND pid=$2`, owner, pid)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// SavePart notes the text one Matrix message put in a post, to find it again once the forum
// has joined several messages in one.
func (s *Store) SavePart(ctx context.Context, owner, event string, pid int64, body string) error {
	return s.exec(ctx, `INSERT INTO my_parts VALUES ($1,$2,$3,$4)
		ON CONFLICT (owner, event_id) DO UPDATE SET pid=$3, body=$4`, owner, event, pid, body)
}

// Part gives the post and text of a Matrix message; the post is zero when there is none.
func (s *Store) Part(ctx context.Context, owner, event string) (pid int64, body string, err error) {
	_, err = s.one(ctx, `SELECT pid, body FROM my_parts WHERE owner=$1 AND event_id=$2`, []any{owner, event}, &pid, &body)
	return
}

// DropPart forgets one message of a post and returns another one of it, if any.
func (s *Store) DropPart(ctx context.Context, owner, event string, pid int64) (other string, err error) {
	if err = s.exec(ctx, `DELETE FROM my_parts WHERE owner=$1 AND event_id=$2`, owner, event); err != nil {
		return "", err
	}
	_, err = s.one(ctx, `SELECT event_id FROM my_parts WHERE owner=$1 AND pid=$2 LIMIT 1`, []any{owner, pid}, &other)
	return
}

func (s *Store) DropParts(ctx context.Context, owner string, pid int64) error {
	return s.exec(ctx, `DELETE FROM my_parts WHERE owner=$1 AND pid=$2`, owner, pid)
}

// ThreadRef names a thread and the forum it is in.
type ThreadRef struct{ ID, ForumID int64 }

// RecentThreads lists the threads holding the newest posts this person's rooms show.
func (s *Store) RecentThreads(ctx context.Context, owner string, limit int) ([]ThreadRef, error) {
	rows, err := s.db.Query(ctx, `SELECT tid, max(fid) FROM my_posts WHERE owner=$1
		GROUP BY tid ORDER BY max(pid) DESC LIMIT $2`, owner, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ThreadRef])
}

// PartEvents lists the Matrix messages that make up a post.
func (s *Store) PartEvents(ctx context.Context, owner string, pid int64) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT event_id FROM my_parts WHERE owner=$1 AND pid=$2`, owner, pid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
