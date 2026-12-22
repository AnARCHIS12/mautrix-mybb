package forum

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql" // database/sql driver
)

const guestGroup = 1

// Reader only ever runs SELECT statements: its database account needs no other right.
type Reader struct {
	db     *sql.DB
	prefix string
}

// Open connects to MyBB. The prefix is validated by the configuration loader.
func Open(dsn, prefix string) (*Reader, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open MyBB database: %w", err)
	}
	db.SetConnMaxLifetime(3 * time.Minute)
	db.SetMaxOpenConns(4)
	return &Reader{db: db, prefix: prefix}, nil
}

func (r *Reader) Close() error { return r.db.Close() }

func (r *Reader) q(query string) string { return strings.ReplaceAll(query, "{p}", r.prefix) }

func scanAll[T any](rows *sql.Rows, err error, scan func(*sql.Rows, *T) error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var item T
		if err = scan(rows, &item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Forums returns the categories and forums a guest can read.
func (r *Reader) Forums(ctx context.Context) ([]Forum, error) {
	rows, err := r.db.QueryContext(ctx, r.q(`SELECT fid, pid, name, description, type, parentlist, active, password
		FROM {p}forums WHERE linkto = '' ORDER BY pid, disporder, fid`))
	all, err := scanAll(rows, err, func(rows *sql.Rows, f *rawForum) error {
		var kind string
		err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.Topic, &kind, &f.parentList, &f.active, &f.password)
		f.Category = kind == "c"
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read forums: %w", err)
	}
	perForum, group, err := r.guestRights(ctx)
	if err != nil {
		return nil, err
	}
	return visibleForums(all, perForum, group), nil
}

func (r *Reader) guestRights(ctx context.Context) (map[int64]guestRights, guestRights, error) {
	var group guestRights
	err := r.db.QueryRowContext(ctx, r.q(`SELECT canview, canviewthreads FROM {p}usergroups WHERE gid = ?`),
		guestGroup).Scan(&group.view, &group.threads)
	if err != nil {
		return nil, group, fmt.Errorf("read guest group: %w", err)
	}
	type row struct {
		fid int64
		guestRights
	}
	rows, err := r.db.QueryContext(ctx, r.q(`SELECT fid, canview, canviewthreads, canonlyviewownthreads
		FROM {p}forumpermissions WHERE gid = ?`), guestGroup)
	list, err := scanAll(rows, err, func(rows *sql.Rows, p *row) error {
		return rows.Scan(&p.fid, &p.view, &p.threads, &p.onlyOwn)
	})
	if err != nil {
		return nil, group, fmt.Errorf("read forum permissions: %w", err)
	}
	out := make(map[int64]guestRights, len(list))
	for _, p := range list {
		out[p.fid] = p.guestRights
	}
	return out, group, nil
}

const hashExpr = `MD5(CONCAT(IF(p.pid = t.firstpost, t.subject, ''), CHAR(0), p.message))`

// Index lists the visible posts with an identifier above since, oldest first.
func (r *Reader) Index(ctx context.Context, since int64) ([]PostRef, error) {
	rows, err := r.db.QueryContext(ctx, r.q(`SELECT p.pid, p.tid, p.fid, `+hashExpr+`
		FROM {p}posts p JOIN {p}threads t ON t.tid = p.tid
		WHERE p.pid > ? AND p.visible = 1 AND t.visible = 1 AND t.closed NOT LIKE 'moved|%'
		ORDER BY p.pid`), since)
	return scanAll(rows, err, func(rows *sql.Rows, p *PostRef) error {
		return rows.Scan(&p.ID, &p.ThreadID, &p.ForumID, &p.Hash)
	})
}

const postQuery = `SELECT p.pid, p.tid, p.fid, p.uid, p.username, t.subject, p.message, p.dateline,
	p.pid = t.firstpost, ` + hashExpr + `
	FROM {p}posts p JOIN {p}threads t ON t.tid = p.tid WHERE p.visible = 1 AND t.visible = 1 AND `

func (r *Reader) post(ctx context.Context, where string, arg int64) (*Post, error) {
	var p Post
	err := r.db.QueryRowContext(ctx, r.q(postQuery+where), arg).Scan(&p.ID, &p.ThreadID, &p.ForumID,
		&p.AuthorID, &p.Author, &p.Subject, &p.Message, &p.Timestamp, &p.First, &p.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read post: %w", err)
	}
	return &p, nil
}

// Post returns a visible post, or nil when it does not exist or is hidden.
func (r *Reader) Post(ctx context.Context, pid int64) (*Post, error) {
	return r.post(ctx, "p.pid = ?", pid)
}

// FirstPost returns the opening post of a thread, or nil.
func (r *Reader) FirstPost(ctx context.Context, tid int64) (*Post, error) {
	return r.post(ctx, "p.tid = ? AND p.pid = t.firstpost", tid)
}

// Replies counts every post, hidden ones included, of a thread besides the opening one.
func (r *Reader) Replies(ctx context.Context, tid int64) (n int, err error) {
	err = r.db.QueryRowContext(ctx, r.q(`SELECT COUNT(*) FROM {p}posts p JOIN {p}threads t ON t.tid = p.tid
		WHERE p.tid = ? AND p.pid <> t.firstpost`), tid).Scan(&n)
	return n, err
}

// User returns the public part of a member profile.
func (r *Reader) User(ctx context.Context, uid int64) (*User, error) {
	u := User{ID: uid}
	err := r.db.QueryRowContext(ctx, r.q(`SELECT username, avatar FROM {p}users WHERE uid = ?`), uid).
		Scan(&u.Name, &u.Avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

// LastPostID is taken before writing, so that the post just created can be found again.
func (r *Reader) LastPostID(ctx context.Context) (pid int64, err error) {
	err = r.db.QueryRowContext(ctx, r.q(`SELECT COALESCE(MAX(pid), 0) FROM {p}posts`)).Scan(&pid)
	return pid, err
}

// Created finds the post an account has just written, held for moderation or not.
// A zero tid looks for a new thread in forum fid.
func (r *Reader) Created(ctx context.Context, after, uid, tid, fid int64) (PostRef, bool, error) {
	var p PostRef
	err := r.db.QueryRowContext(ctx, r.q(`SELECT p.pid, p.tid, p.fid, `+hashExpr+`
		FROM {p}posts p JOIN {p}threads t ON t.tid = p.tid
		WHERE p.pid > ? AND p.uid = ? AND (p.tid = ? OR (? = 0 AND p.fid = ? AND p.pid = t.firstpost))
		ORDER BY p.pid LIMIT 1`), after, uid, tid, tid, fid).Scan(&p.ID, &p.ThreadID, &p.ForumID, &p.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}

// Visibility reports MyBB's own flag: 1 shown, 0 held for approval, -1 deleted.
func (r *Reader) Visibility(ctx context.Context, pid int64) (visible int, exists bool, err error) {
	err = r.db.QueryRowContext(ctx, r.q(`SELECT visible FROM {p}posts WHERE pid = ?`), pid).Scan(&visible)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return visible, err == nil, err
}

func (r *Reader) settings(ctx context.Context) (map[string]string, error) {
	type pair struct{ name, value string }
	rows, err := r.db.QueryContext(ctx, r.q(`SELECT name, value FROM {p}settings
		WHERE name IN ('boardclosed', 'postmergemins', 'postmergeuignore', 'postmergefignore')`))
	list, err := scanAll(rows, err, func(rows *sql.Rows, p *pair) error { return rows.Scan(&p.name, &p.value) })
	if err != nil {
		return nil, fmt.Errorf("read forum settings: %w", err)
	}
	out := make(map[string]string, len(list))
	for _, p := range list {
		out[p.name] = p.value
	}
	return out, nil
}

// Closed reports that the administrators have taken the whole board offline.
func (r *Reader) Closed(ctx context.Context) (bool, error) {
	settings, err := r.settings(ctx)
	return settings["boardclosed"] == "1", err
}

// WouldMerge reports whether MyBB would append a new message of this account to its
// previous one. A zero tid asks whether the account is exposed to merging at all.
func (r *Reader) WouldMerge(ctx context.Context, uid, tid int64) (bool, error) {
	settings, err := r.settings(ctx)
	if err != nil {
		return false, err
	}
	minutes, _ := strconv.Atoi(settings["postmergemins"]) // empty or 0 turns merging off
	if minutes == 0 {
		return false, nil
	}
	var group int64
	var extra string
	err = r.db.QueryRowContext(ctx, r.q(`SELECT usergroup, additionalgroups FROM {p}users WHERE uid = ?`), uid).
		Scan(&group, &extra)
	if err != nil {
		return false, fmt.Errorf("read account groups: %w", err)
	}
	exempt := settings["postmergeuignore"]
	for _, id := range append(strings.Split(extra, ","), strconv.FormatInt(group, 10)) {
		if exempt == "-1" || listed(exempt, id) {
			return false, nil
		}
	}
	if tid == 0 {
		return true, nil
	}
	var fid int64
	err = r.db.QueryRowContext(ctx, r.q(`SELECT fid FROM {p}threads
		WHERE tid = ? AND lastposteruid = ? AND lastpost >= UNIX_TIMESTAMP() - ?`), tid, uid, minutes*60+60).Scan(&fid)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	ignored := settings["postmergefignore"]
	return err == nil && ignored != "-1" && !listed(ignored, strconv.FormatInt(fid, 10)), err
}

func listed(list, id string) bool {
	return id != "" && slices.Contains(strings.Split(strings.ReplaceAll(list, " ", ""), ","), id)
}
