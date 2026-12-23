// Package config loads the YAML configuration and the secrets from the environment.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	ModeMirror   = "mirror"
	ModePersonal = "personal"
)

type Config struct {
	// Mode is "mirror" (the forum's database, rooms for everyone) or "personal" (each
	// person logs in and gets private rooms with what their account sees).
	Mode     string `yaml:"mode"`
	Language string `yaml:"language"`
	MyBB     struct {
		URL         string `yaml:"url"`
		DSN         string `yaml:"database_dsn"`
		Prefix      string `yaml:"table_prefix"`
		BotUser     string `yaml:"bot_username"`
		BotPassword string `yaml:"bot_password"`
	} `yaml:"mybb"`
	Matrix struct {
		Homeserver     string   `yaml:"homeserver"`
		Domain         string   `yaml:"domain"`
		Registration   string   `yaml:"registration"`
		ListenHost     string   `yaml:"listen_host"`
		ListenPort     uint16   `yaml:"listen_port"`
		AppserviceURL  string   `yaml:"appservice_url"`
		Federate       bool     `yaml:"federate"`
		AllowedServers []string `yaml:"allowed_servers"`
		Invite         []string `yaml:"invite"`
		// DoublePuppet is the token of a second registration covering people's own accounts,
		// so that what they wrote on the forum appears as theirs (personal mode).
		DoublePuppet string `yaml:"double_puppet_token"`
		// FlatReplies shows the replies of a topic in the room itself instead of a thread.
		FlatReplies bool `yaml:"flat_replies"`
	} `yaml:"matrix"`
	Database  string `yaml:"database_url"`
	SecretKey string `yaml:"secret_key"`
	Sync      struct {
		Interval      time.Duration `yaml:"interval"`
		FullInterval  time.Duration `yaml:"full_interval"`
		InitialImport bool          `yaml:"initial_import"`
		// Personal mode only.
		HistoryPages    int  `yaml:"history_pages"`
		ForumPages      int  `yaml:"forum_pages"`
		PrivateMessages bool `yaml:"private_messages"`
		// RecentThreads are read again every RecentInterval, to see edits and removals soon.
		RecentThreads  int           `yaml:"recent_threads"`
		RecentInterval time.Duration `yaml:"recent_interval"`
	} `yaml:"sync"`
}

// Load reads the file, expanding ${VAR} references so that no secret has to be written in it.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}
	cfg := &Config{Language: "eo", Mode: ModeMirror}
	cfg.MyBB.Prefix = "mybb_"
	cfg.Matrix.ListenHost = "0.0.0.0"
	cfg.Matrix.ListenPort = 29345
	cfg.Sync.InitialImport = true
	cfg.Sync.HistoryPages = 5
	cfg.Sync.RecentThreads = 20
	cfg.Sync.PrivateMessages = true
	if err = yaml.Unmarshal([]byte(os.ExpandEnv(string(raw))), cfg); err != nil {
		return nil, fmt.Errorf("parse configuration: %w", err)
	}
	// Reading somebody else's pages costs them more than reading our own database.
	interval, full := 10*time.Second, 5*time.Minute
	if cfg.Mode == ModePersonal {
		interval, full = time.Minute, 6*time.Hour
	}
	cfg.Sync.Interval = cmp.Or(cfg.Sync.Interval, interval)
	cfg.Sync.FullInterval = cmp.Or(cfg.Sync.FullInterval, full)
	cfg.Sync.RecentInterval = cmp.Or(cfg.Sync.RecentInterval, 5*time.Minute)
	if len(cfg.Matrix.AllowedServers) == 0 {
		cfg.Matrix.AllowedServers = []string{cfg.Matrix.Domain}
	}
	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	required := map[string]string{
		"mybb.url": c.MyBB.URL, "mybb.database_dsn": c.MyBB.DSN,
		"mybb.bot_username": c.MyBB.BotUser, "mybb.bot_password": c.MyBB.BotPassword,
		"matrix.homeserver": c.Matrix.Homeserver, "matrix.domain": c.Matrix.Domain,
		"matrix.registration": c.Matrix.Registration, "database_url": c.Database,
	}
	var errs []error
	switch c.Mode {
	case ModeMirror:
	case ModePersonal:
		// No database and no robot account: each person brings their own.
		delete(required, "mybb.database_dsn")
		delete(required, "mybb.bot_username")
		delete(required, "mybb.bot_password")
	default:
		errs = append(errs, errors.New(`mode must be "mirror" or "personal"`))
	}
	for name, value := range required {
		if value == "" {
			errs = append(errs, fmt.Errorf("missing setting %s", name))
		}
	}
	if len(c.SecretKey) < 32 {
		errs = append(errs, errors.New("secret_key must be at least 32 characters"))
	}
	if !validPrefix(c.MyBB.Prefix) {
		errs = append(errs, errors.New("mybb.table_prefix may only contain letters, digits and _"))
	}
	if c.Sync.Interval < time.Second || c.Sync.FullInterval < c.Sync.Interval {
		errs = append(errs, errors.New("sync intervals are too short"))
	}
	return errors.Join(errs...)
}

func validPrefix(prefix string) bool {
	for _, r := range prefix {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
