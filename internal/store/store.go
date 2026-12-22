// Package store keeps the correspondences, the linked accounts and the outgoing queue in PostgreSQL.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS rooms (
	key text PRIMARY KEY, room_id text NOT NULL UNIQUE, name text NOT NULL, topic text NOT NULL,
	parent text NOT NULL, visible boolean NOT NULL DEFAULT true);
CREATE TABLE IF NOT EXISTS posts (
	pid bigint PRIMARY KEY, tid bigint NOT NULL, fid bigint NOT NULL, room_id text NOT NULL,
	event_id text NOT NULL, origin text NOT NULL, sender text NOT NULL, hash text NOT NULL,
	first boolean NOT NULL, via_bot boolean NOT NULL DEFAULT false);
CREATE INDEX IF NOT EXISTS posts_event ON posts (event_id);
CREATE INDEX IF NOT EXISTS posts_thread ON posts (tid, first);
ALTER TABLE posts ADD COLUMN IF NOT EXISTS held boolean NOT NULL DEFAULT false;
ALTER TABLE posts ADD COLUMN IF NOT EXISTS edits text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS ghosts (uid bigint PRIMARY KEY, name text NOT NULL, avatar text NOT NULL);
CREATE TABLE IF NOT EXISTS links (mxid text PRIMARY KEY, username text NOT NULL, token bytea NOT NULL);
CREATE TABLE IF NOT EXISTS queue (
	seq bigserial PRIMARY KEY, event_id text NOT NULL UNIQUE, event jsonb NOT NULL,
	attempts int NOT NULL DEFAULT 0, next_try timestamptz NOT NULL DEFAULT now(),
	done boolean NOT NULL DEFAULT false, last_error text NOT NULL DEFAULT '');
ALTER TABLE queue ADD COLUMN IF NOT EXISTS room text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS state (key text PRIMARY KEY, value text NOT NULL);
CREATE TABLE IF NOT EXISTS my_rooms (
	owner text NOT NULL, key text NOT NULL, room_id text NOT NULL UNIQUE, PRIMARY KEY (owner, key));
CREATE TABLE IF NOT EXISTS my_posts (
	owner text NOT NULL, pid bigint NOT NULL, tid bigint NOT NULL, fid bigint NOT NULL, event_id text NOT NULL,
	hash text NOT NULL, from_matrix boolean NOT NULL, edits text NOT NULL DEFAULT '', merged boolean NOT NULL DEFAULT false,
	PRIMARY KEY (owner, pid));
CREATE TABLE IF NOT EXISTS my_threads (
	owner text NOT NULL, tid bigint NOT NULL, mark text NOT NULL, PRIMARY KEY (owner, tid));
CREATE TABLE IF NOT EXISTS my_files (
	owner text NOT NULL, aid bigint NOT NULL, pid bigint NOT NULL, event_id text NOT NULL, PRIMARY KEY (owner, aid));
CREATE TABLE IF NOT EXISTS my_pms (
	owner text NOT NULL, pmid bigint NOT NULL, event_id text NOT NULL, sender text NOT NULL, subject text NOT NULL,
	PRIMARY KEY (owner, pmid));
ALTER TABLE my_posts ADD COLUMN IF NOT EXISTS own boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS my_parts (
	owner text NOT NULL, event_id text NOT NULL, pid bigint NOT NULL, body text NOT NULL, PRIMARY KEY (owner, event_id));`

// Post origins.
const (
	FromForum  = "forum"
	FromMatrix = "matrix"
	Skipped    = "skipped" // existed before the bridge and initial import was disabled
)

type Room struct {
	Key, ID, Name, Topic, Parent string
	Visible                      bool
}

type Post struct {
	ID, ThreadID, ForumID                 int64
	RoomID, EventID, Origin, Sender, Hash string
	First, ViaBot                         bool
	Held                                  bool   // waiting for a moderator
	Edits                                 string // replacement events, space separated
}

type Link struct {
	MXID, Username string
	Token          []byte
}

type Job struct {
	Seq      int64
	Event    []byte
	Attempts int
}

type Store struct{ db *pgxpool.Pool }

func Open(ctx context.Context, url string) (*Store, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open bridge database: %w", err)
	}
	if _, err = db.Exec(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("prepare bridge database: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() { s.db.Close() }

func (s *Store) exec(ctx context.Context, sql string, args ...any) error {
	_, err := s.db.Exec(ctx, sql, args...)
	return err
}

// one scans a single row and reports whether it exists.
func (s *Store) one(ctx context.Context, sql string, args []any, dest ...any) (bool, error) {
	err := s.db.QueryRow(ctx, sql, args...).Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) Rooms(ctx context.Context) (map[string]Room, error) {
	rows, err := s.db.Query(ctx, `SELECT key, room_id, name, topic, parent, visible FROM rooms`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Room])
	out := make(map[string]Room, len(list))
	for _, r := range list {
		out[r.Key] = r
	}
	return out, err
}

func (s *Store) SaveRoom(ctx context.Context, r Room) error {
	return s.exec(ctx, `INSERT INTO rooms VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (key)
		DO UPDATE SET name=$3, topic=$4, parent=$5, visible=$6`, r.Key, r.ID, r.Name, r.Topic, r.Parent, r.Visible)
}

// RoomKey returns the forum key of a bridged room.
func (s *Store) RoomKey(ctx context.Context, roomID string) (key string, visible bool, err error) {
	_, err = s.one(ctx, `SELECT key, visible FROM rooms WHERE room_id=$1`, []any{roomID}, &key, &visible)
	return
}

const postColumns = `pid, tid, fid, room_id, event_id, origin, sender, hash, first, via_bot, held, edits`

func (s *Store) SavePost(ctx context.Context, p Post) error {
	return s.exec(ctx, `INSERT INTO posts (`+postColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (pid) DO UPDATE SET tid=$2, fid=$3, room_id=$4, event_id=$5, origin=$6, sender=$7,
		hash=$8, first=$9, via_bot=$10, held=$11, edits=$12`, p.ID, p.ThreadID, p.ForumID, p.RoomID, p.EventID, p.Origin,
		p.Sender, p.Hash, p.First, p.ViaBot, p.Held, p.Edits)
}

func (s *Store) findPost(ctx context.Context, where string, args ...any) (*Post, error) {
	var p Post
	found, err := s.one(ctx, `SELECT `+postColumns+` FROM posts WHERE `+where+` LIMIT 1`, args,
		&p.ID, &p.ThreadID, &p.ForumID, &p.RoomID, &p.EventID, &p.Origin, &p.Sender, &p.Hash, &p.First, &p.ViaBot, &p.Held, &p.Edits)
	if !found {
		return nil, err
	}
	return &p, nil
}

func (s *Store) PostByEvent(ctx context.Context, eventID string) (*Post, error) {
	return s.findPost(ctx, `event_id=$1`, eventID)
}

// ThreadRoot is the Matrix event a thread hangs from.
func (s *Store) ThreadRoot(ctx context.Context, tid int64) (*Post, error) {
	return s.findPost(ctx, `tid=$1 AND first AND event_id <> ''`, tid)
}

func (s *Store) Posts(ctx context.Context) (map[int64]Post, error) {
	rows, err := s.db.Query(ctx, `SELECT `+postColumns+` FROM posts`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Post])
	out := make(map[int64]Post, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out, err
}

func (s *Store) DeletePost(ctx context.Context, pid int64) error {
	return s.exec(ctx, `DELETE FROM posts WHERE pid=$1`, pid)
}

func (s *Store) Ghost(ctx context.Context, uid int64) (name, avatar string, err error) {
	_, err = s.one(ctx, `SELECT name, avatar FROM ghosts WHERE uid=$1`, []any{uid}, &name, &avatar)
	return
}

func (s *Store) SaveGhost(ctx context.Context, uid int64, name, avatar string) error {
	return s.exec(ctx, `INSERT INTO ghosts VALUES ($1,$2,$3)
		ON CONFLICT (uid) DO UPDATE SET name=$2, avatar=$3`, uid, name, avatar)
}

func (s *Store) Link(ctx context.Context, mxid string) (*Link, error) {
	l := Link{MXID: mxid}
	found, err := s.one(ctx, `SELECT username, token FROM links WHERE mxid=$1`, []any{mxid}, &l.Username, &l.Token)
	if !found {
		return nil, err
	}
	return &l, nil
}

func (s *Store) SaveLink(ctx context.Context, l Link) error {
	return s.exec(ctx, `INSERT INTO links VALUES ($1,$2,$3)
		ON CONFLICT (mxid) DO UPDATE SET username=$2, token=$3`, l.MXID, l.Username, l.Token)
}

func (s *Store) DeleteLink(ctx context.Context, mxid string) error {
	return s.exec(ctx, `DELETE FROM links WHERE mxid=$1`, mxid)
}

// Rejected reports an error due to the data itself (SQLSTATE class 22), which no retry fixes.
func Rejected(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && strings.HasPrefix(pg.Code, "22")
}

// Enqueue records a Matrix event once, however many times the homeserver delivers it.
func (s *Store) Enqueue(ctx context.Context, eventID, room string, event []byte) error {
	return s.exec(ctx, `INSERT INTO queue (event_id, event, room) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
		eventID, event, room)
}

// NextJob returns a due event. Order is kept inside a room; a room waiting for a retry
// does not hold back the others.
func (s *Store) NextJob(ctx context.Context) (*Job, error) {
	var j Job
	found, err := s.one(ctx, `SELECT seq, event, attempts FROM (
		SELECT DISTINCT ON (room) seq, event, attempts, next_try FROM queue WHERE NOT done ORDER BY room, seq
		) heads WHERE next_try <= now() ORDER BY seq LIMIT 1`, nil, &j.Seq, &j.Event, &j.Attempts)
	if !found {
		return nil, err
	}
	return &j, nil
}

// Finish closes a job and drops the event content, keeping only the error if there was one.
func (s *Store) Finish(ctx context.Context, seq int64, failure string) error {
	return s.exec(ctx, `UPDATE queue SET done=true, event='{}', last_error=$2 WHERE seq=$1`, seq, failure)
}

// Claim marks a job as started, for writes that must never be attempted twice.
func (s *Store) Claim(ctx context.Context, seq int64) error {
	return s.exec(ctx, `UPDATE queue SET attempts=attempts+1 WHERE seq=$1`, seq)
}

func (s *Store) Retry(ctx context.Context, seq int64, delay time.Duration, failure string) error {
	return s.exec(ctx, `UPDATE queue SET attempts=attempts+1, next_try=$2, last_error=$3 WHERE seq=$1`,
		seq, time.Now().Add(delay), failure)
}

func (s *Store) Value(ctx context.Context, key string) (value string, err error) {
	_, err = s.one(ctx, `SELECT value FROM state WHERE key=$1`, []any{key}, &value)
	return
}

func (s *Store) SetValue(ctx context.Context, key, value string) error {
	return s.exec(ctx, `INSERT INTO state VALUES ($1,$2) ON CONFLICT (key) DO UPDATE SET value=$2`, key, value)
}
