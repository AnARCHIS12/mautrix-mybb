// Package bridge mirrors a MyBB forum into Matrix and carries Matrix messages back.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/config"
	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/i18n"
	"mautrix-mybb/internal/store"
)

const ghostPrefix = "_mybb_"

type Bridge struct {
	cfg    *config.Config
	log    *slog.Logger
	as     *appservice.AppService
	db     *store.Store
	reader *forum.Reader
	tr     i18n.Printer
	sealer sealer

	// mu keeps forum polling and forum writing apart, so that a post written by the
	// bridge is recorded before the next poll can see it.
	mu       sync.Mutex
	bot      *forum.Session
	lastFull time.Time
	wake     chan struct{}
	// keep stores a freshly linked account.
	keep func(ctx context.Context, link store.Link, forumUID int64) error
	// lastLogin is only touched by the event loop, which handles one event at a time.
	lastLogin map[id.UserID]time.Time
}

func New(cfg *config.Config, as *appservice.AppService, db *store.Store, reader *forum.Reader, log *slog.Logger) (*Bridge, error) {
	seal, err := newSealer(cfg.SecretKey)
	if err != nil {
		return nil, err
	}
	b := &Bridge{cfg: cfg, log: log, as: as, db: db, reader: reader, sealer: seal,
		tr: i18n.New(cfg.Language), wake: make(chan struct{}, 1), lastLogin: map[id.UserID]time.Time{}}
	b.keep = func(ctx context.Context, link store.Link, _ int64) error { return db.SaveLink(ctx, link) }
	return b, nil
}

// Run serves the appservice and synchronises until the context ends.
func (b *Bridge) Run(ctx context.Context) error {
	processor := appservice.NewEventProcessor(b.as)
	// One event at a time: the queue must keep the order Matrix delivered.
	processor.ExecMode = appservice.Sync
	processor.On(event.EventMessage, b.receive)
	processor.On(event.EventRedaction, b.receive)
	processor.On(event.StateMember, b.invited)
	processor.On(event.EventEncrypted, b.encrypted)
	processor.Start(ctx)
	go b.as.Start()
	defer b.as.Stop()

	if err := b.waitForMatrix(ctx); err != nil {
		return err
	}
	if err := b.checkRobot(ctx); err != nil {
		return err
	}
	b.as.Ready = true
	go b.drain(ctx)

	ticker := time.NewTicker(b.cfg.Sync.Interval)
	defer ticker.Stop()
	for {
		if err := b.poll(ctx); err != nil && ctx.Err() == nil {
			b.log.Error("synchronisation failed, will retry", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (b *Bridge) waitForMatrix(ctx context.Context) error {
	for {
		err := b.as.BotIntent().EnsureRegistered(ctx)
		if err == nil {
			return nil
		}
		b.log.Warn("homeserver not ready", "error", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("stopped while waiting for the homeserver: %w", errors.Join(ctx.Err(), err))
		case <-time.After(3 * time.Second):
		}
	}
}

// checkRobot logs the relay account in and refuses to run if MyBB would merge its
// posts: messages from different people would end up in a single post.
func (b *Bridge) checkRobot(ctx context.Context) error {
	session, err := b.robot(ctx)
	if err != nil {
		return err
	}
	merge, err := b.reader.WouldMerge(ctx, session.UserID(), 0)
	if err != nil {
		return err
	}
	if merge {
		return errors.New("MyBB merges the consecutive posts of the bot account: add one of its groups " +
			"to the post merging exemptions (setting postmergeuignore)")
	}
	return nil
}

func (b *Bridge) ghostID(uid int64) id.UserID {
	return id.NewUserID(fmt.Sprintf("%s%d", ghostPrefix, uid), b.cfg.Matrix.Domain)
}

// ours reports whether a Matrix account belongs to the bridge itself.
func (b *Bridge) ours(user id.UserID) bool {
	local, server, err := user.Parse()
	return user == b.as.BotMXID() ||
		(err == nil && server == b.cfg.Matrix.Domain && strings.HasPrefix(local, ghostPrefix))
}
