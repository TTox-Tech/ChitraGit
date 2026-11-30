// Package frontend opens an archive the same way for every front end: the CLI,
// the TUI and the desktop app. It finds the archive, loads its settings,
// opens its database and, for writes, finds git and takes the archive lock.
// It holds no business logic of its own: that stays in internal/engine.
package frontend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TTox-Tech/chitragit/internal/config"
	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/i18n"
	"github.com/TTox-Tech/chitragit/internal/platform"
)

// Session is what scan, sync, status and ls need: the archive, its
// settings and database, and (for commands that write) git and the lock.
type Session struct {
	Arc  *engine.Archive
	Cfg  *config.Config
	St   *engine.Store
	Git  *engine.GitRunner
	Lock *engine.ArchiveLock
}

// Close closes the database and releases the lock, if held.
func (s *Session) Close() {
	if s.St != nil {
		s.St.Close()
	}
	_ = s.Lock.Release()
}

// FindArchive opens path, or searches upward from the working folder
// when path is empty.
func FindArchive(path string) (*engine.Archive, error) {
	if path != "" {
		return engine.OpenArchive(path)
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return engine.FindArchive(wd)
}

// LoadConfig merges user and (if arc is not nil) archive configuration,
// and switches the message language to the configured one.
func LoadConfig(arc *engine.Archive) (*config.Config, []config.Warning, error) {
	src := config.Sources{}
	if f, err := platform.UserConfigFile(); err == nil {
		src.UserFile = f
	}
	if arc != nil {
		src.ArchiveFile = arc.ConfigFile()
	}
	cfg, warnings, err := config.Load(src)
	if err == nil {
		i18n.SetLanguage(cfg.UI.Language)
	}
	return cfg, warnings, err
}

// Open prepares a session on arc with settings cfg. With write set it also
// finds git and takes the archive lock (named after command), so two runs
// never change the same archive at once. warn gets messages the user
// should see; it may be nil.
func Open(ctx context.Context, arc *engine.Archive, cfg *config.Config, command string, write bool, warn func(string)) (*Session, error) {
	s := &Session{Arc: arc, Cfg: cfg}
	if write {
		var v engine.GitVersion
		var err error
		if s.Git, v, err = engine.Git(ctx, 0); err != nil {
			return nil, err
		}
		if ids := v.KnownCVEs(); len(ids) > 0 && cfg.Sync.Submodules {
			// Both flaws need submodules, so stop fetching them until git is updated.
			cfg.Sync.Submodules = false
			if warn != nil {
				warn(i18n.T("sync.git_cves", "version", v, "ids", strings.Join(ids, ", ")))
			}
		}
		if cfg.Sync.LFS == "always" {
			s.Git.DownloadLFS()
		}
		if s.Lock, err = arc.Acquire(command); err != nil {
			return nil, err
		}
	}
	var err error
	if s.St, err = engine.OpenStore(ctx, arc.DBFile()); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// ScanOptions is the scan settings of the archive.
func (s *Session) ScanOptions() engine.ScanOptions {
	return engine.ScanOptions{MaxDepth: s.Cfg.Scan.MaxDepth, Exclude: s.Cfg.Scan.Exclude, FollowSymlinks: s.Cfg.Scan.FollowSymlinks,
		CacheFile: s.Arc.ScanCacheFile()}
}

// TokenStore returns the token store in the user config dir.
func TokenStore() (*engine.AuthStore, error) {
	dir, err := platform.ConfigDir()
	if err != nil {
		return nil, err
	}
	return engine.NewAuthStore(dir), nil
}

// Registry builds provider API clients that use the saved tokens.
func Registry(ctx context.Context, cfg *config.Config) *engine.ProviderRegistry {
	reg := &engine.ProviderRegistry{Hosts: cfg.Providers.Hosts}
	if dir, err := platform.CacheDir(); err == nil {
		reg.ETags = engine.ProviderETags(filepath.Join(dir, "http"))
	}
	tokens, err := TokenStore()
	if err != nil {
		return reg
	}
	reg.Token = func(host string) string { return tokens.Lookup(ctx, reg.KindOf(host), host).Value }
	return reg
}

// WithProviders turns on the API features of a sync: smart skip and the
// archive guardian.
func (s *Session) WithProviders(ctx context.Context, req *engine.SyncRequest) {
	req.Providers = Registry(ctx, s.Cfg)
	req.SmartSkip = s.Cfg.Providers.SmartSkip
	req.Guardian = engine.GuardianOptions{Confirmations: s.Cfg.Guardian.RescueConfirmations,
		AutoBundle: s.Cfg.Guardian.AutoBundleRescued, BundlesDir: s.Arc.BundlesDir()}
}

// RulesDir is where the KodeKavach rules pack is kept.
func RulesDir() (string, error) {
	d, err := platform.CacheDir()
	if err != nil {
		return "", &core.Error{Category: core.CatEnvironment, Message: "cannot find the user cache folder", Err: err}
	}
	return engine.RulesDir(d), nil
}

// ShieldOptions loads what KodeKavach Shield needs: the rules pack (no
// network: a weekly refresh happens in `audit`) and the quarantine folder.
func ShieldOptions(cfg *config.Config) (*engine.ShieldOptions, error) {
	dir, err := RulesDir()
	if err != nil {
		return nil, err
	}
	pack, warn := engine.LoadRules(dir)
	if pack == nil {
		return nil, warn
	}
	q, err := QuarantineDir()
	if err != nil {
		return nil, err
	}
	return &engine.ShieldOptions{Pack: pack, BlockAt: engine.SevHigh, Quarantine: q,
		Limits: engine.DefaultLimits(), Policy: ShieldPolicy(cfg)}, nil
}

// QuarantineDir is where blocked clones are kept, outside the archive.
func QuarantineDir() (string, error) {
	data, err := platform.DataDir()
	if err != nil {
		return "", &core.Error{Category: core.CatEnvironment, Message: "cannot find the user data folder", Err: err}
	}
	return filepath.Join(data, "quarantine"), nil
}

// ShieldPolicy is the [shield] allow and deny lists from the config.
func ShieldPolicy(cfg *config.Config) engine.ShieldPolicy {
	return engine.ShieldPolicy{Allow: cfg.Shield.Allow, Deny: cfg.Shield.Deny}
}

// CloneOptions builds clone settings from the config. Every new repo goes
// through the KodeKavach Shield gate; blocked ones are kept in the user
// data folder, outside the archive.
func (s *Session) CloneOptions() (engine.CloneOptions, error) {
	shield, err := ShieldOptions(s.Cfg)
	if err != nil {
		return engine.CloneOptions{}, err
	}
	return engine.CloneOptions{Root: s.Arc.Root, TmpDir: filepath.Join(s.Arc.Meta(), "tmp"), Layout: s.Cfg.Clone.Layout,
		Mirror: s.Cfg.Clone.Type == "mirror", Timeout: time.Duration(s.Cfg.Sync.Timeout), Shield: shield}, nil
}

// SyncOptions is engine.SyncOptions with the KodeKavach Shield sync gate
// on, run with git. The Shield options it returns are also what the
// baseline scan of repos already on disk uses.
func (s *Session) SyncOptions(git *engine.GitRunner) (engine.SyncerOptions, *engine.ShieldOptions, error) {
	opts := engine.SyncOptions(s.Cfg.Sync)
	shield, err := ShieldOptions(s.Cfg)
	if err != nil {
		return opts, nil, err
	}
	opts.Shield = engine.SyncShield(git, shield)
	return opts, shield, nil
}
