// Command mautrix-mybb bridges a MyBB forum and a Matrix homeserver.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/rs/zerolog"
	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/id"

	"mautrix-mybb/internal/bridge"
	"mautrix-mybb/internal/config"
	"mautrix-mybb/internal/forum"
	"mautrix-mybb/internal/store"
)

func main() {
	path := flag.String("config", "config.yaml", "configuration file")
	generate := flag.Bool("generate-registration", false, "write the appservice registration file and exit")
	puppet := flag.String("generate-double-puppet", "",
		"write the registration letting the bridge write as this Matrix account, and exit")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path, *generate, *puppet, log); err != nil {
		log.Error("stopped", "error", err)
		stop()
		os.Exit(1)
	}
}

// register creates the file shared with the homeserver. It never overwrites one.
func register(cfg *config.Config) error {
	if _, err := os.Stat(cfg.Matrix.Registration); err == nil {
		return fmt.Errorf("%s already exists", cfg.Matrix.Registration)
	}
	reg := appservice.CreateRegistration()
	reg.ID, reg.SenderLocalpart, reg.URL = "mybb", "_mybb_bot", cfg.Matrix.AppserviceURL
	limited := false
	reg.RateLimited = &limited
	domain := regexp.QuoteMeta(cfg.Matrix.Domain)
	reg.Namespaces.UserIDs.Register(regexp.MustCompile(`^@_mybb_.*:`+domain+`$`), true)
	reg.Namespaces.RoomAliases.Register(regexp.MustCompile(`^#_mybb_.*:`+domain+`$`), true)
	return reg.Save(cfg.Matrix.Registration)
}

// doublePuppet creates the second registration: no events are sent to it, and it reaches
// one account only. It never overwrites a file.
func doublePuppet(cfg *config.Config, account string) error {
	local, domain, err := id.UserID(account).Parse()
	if err != nil || local == "" || domain != cfg.Matrix.Domain {
		return fmt.Errorf("%q is not an account of %s", account, cfg.Matrix.Domain)
	}
	path := filepath.Join(filepath.Dir(cfg.Matrix.Registration), "double-puppet.yaml")
	if _, err = os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	reg := appservice.CreateRegistration()
	reg.ID, reg.SenderLocalpart = "mybb-double-puppet", "_mybb_puppet"
	reg.URL = "" // nothing about that account is ever sent to the bridge
	limited := false
	reg.RateLimited = &limited
	reg.Namespaces.UserIDs.Register(regexp.MustCompile("^"+regexp.QuoteMeta(account)+"$"), false)
	if err = reg.Save(path); err != nil {
		return err
	}
	fmt.Printf("%s written. Declare it on the homeserver, then set matrix.double_puppet_token to its as_token.\n", path)
	return nil
}

func run(ctx context.Context, path string, generate bool, puppet string, log *slog.Logger) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if generate {
		return register(cfg)
	}
	if puppet != "" {
		return doublePuppet(cfg, puppet)
	}
	registration, err := appservice.LoadRegistration(cfg.Matrix.Registration)
	if err != nil {
		return fmt.Errorf("load registration: %w", err)
	}
	as, err := appservice.CreateFull(appservice.CreateOpts{
		Registration: registration, HomeserverDomain: cfg.Matrix.Domain, HomeserverURL: cfg.Matrix.Homeserver,
		HostConfig: appservice.HostConfig{Hostname: cfg.Matrix.ListenHost, Port: cfg.Matrix.ListenPort},
	})
	if err != nil {
		return fmt.Errorf("create appservice: %w", err)
	}
	as.Log = zerolog.New(os.Stderr).Level(zerolog.WarnLevel).With().Timestamp().Logger()
	db, err := store.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	log.Info("bridge started", "mode", cfg.Mode, "forum", cfg.MyBB.URL, "homeserver", cfg.Matrix.Domain)
	if cfg.Mode == config.ModePersonal {
		service, err := bridge.New(cfg, as, db, nil, log)
		if err != nil {
			return err
		}
		return service.RunPersonal(ctx)
	}
	reader, err := forum.Open(cfg.MyBB.DSN, cfg.MyBB.Prefix)
	if err != nil {
		return err
	}
	defer reader.Close()
	service, err := bridge.New(cfg, as, db, reader, log)
	if err != nil {
		return err
	}
	return service.Run(ctx)
}
