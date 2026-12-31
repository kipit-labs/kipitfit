package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the phone's zone for imports, wherever the server runs

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	kipitidclient "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/config"
	httpdelivery "github.com/kipit-labs/kipitfit/internal/delivery/http"
	"github.com/kipit-labs/kipitfit/internal/delivery/mcp"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/exercisedb"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/importer"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/media"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/ogimage"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/webpush"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/exports"
	"github.com/kipit-labs/kipitfit/internal/usecase/imports"
	librarysvc "github.com/kipit-labs/kipitfit/internal/usecase/library"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/programs"
	"github.com/kipit-labs/kipitfit/internal/usecase/push"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
	"github.com/kipit-labs/kipitfit/internal/usecase/users"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
	"github.com/kipit-labs/kipitfit/web"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"
	"github.com/kipit-labs/kipitid/accounts/smtp"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

// serveDemo, in the browser's build, takes the place of serve (demo_js.go).
var serveDemo func() error

func main() {
	run := serve
	if serveDemo != nil {
		run = serveDemo
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "pack":
			run = func() error { return packCmd(os.Args[2:]) }
		case "leave-kipitid":
			run = func() error { return leaveCmd(os.Args[2:]) }
		}
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// openMedia connects to the media bucket, or returns nil when none is set.
func openMedia(cfg config.Config) (domain.MediaStore, error) {
	if cfg.S3Endpoint == "" {
		return nil, nil
	}
	return media.NewS3(media.Config{Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket,
		AccessKey: cfg.S3AccessKeyID, SecretKey: cfg.S3SecretAccessKey, Region: cfg.S3Region})
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()

	m, err := openMedia(cfg)
	if err != nil {
		return err
	}
	if m == nil {
		log.Info("media off: no KIPITFIT_S3_ENDPOINT, exercises show equipment icons")
	}
	app, err := wire(ctx, cfg, st, m, webpush.Sender{}, log)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("kipitfit listening", "addr", cfg.Addr, "version", version)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdown)
	app.wait()
	return err
}

// wired is the app wire built.
type wired struct {
	handler http.Handler
	// lib is the library, for the pack import.
	lib *librarysvc.Service
	// wait returns once the pushes and emails on their way are sent.
	wait func()
	// sync pulls kipitid's changes now, nil when not connected to it.
	sync func(context.Context) error
}

// connect is kipitid's sync, when cfg's provider is kipitid: its friends' service in place of the app's, and the
// puller the accounts module's links go through. Nothing when the provider isn't kipitid, or there is none; an
// error when it can't be told (waiting for the issuer first), or when kipitid's sync wrote the database, so the app doesn't run on the wrong copy of
// its friends.
func connect(ctx context.Context, cfg config.Config, st *sqlite.Store, friendships social.Repo, log *slog.Logger) (*kipitidclient.Puller, error) {
	people := st.People(cfg.OIDCIssuer)
	// A database kipitid's sync wrote holds its people and friendships: they'd go stale, and diverge, without it.
	disconnected := func() (*kipitidclient.Puller, error) {
		if cur, err := people.Cursor(ctx); err != nil {
			return nil, err
		} else if cur != (kipitidclient.Cursor{}) {
			return nil, errors.New("this database holds kipitid's people and friendships: it runs connected to kipitid only, " +
				"until it leaves it. To leave and keep everyone, set the KIPITFIT_OIDC_* settings back and run: " +
				"kipitfit leave-kipitid <email of the admin to be>")
		}
		return nil, nil
	}
	if cfg.OIDCIssuer == "" {
		return disconnected()
	}
	// The sync's own client: the API's signs people in. Each try is a new one: a client gives a failed discovery
	// again for a while instead of asking.
	var c *kipitidclient.Client
	ok, err := waitForIssuer(ctx, func(ctx context.Context) (bool, error) {
		c = kipitidclient.New(kipitidclient.Config{Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			AppURL: cfg.AppURL, SecureCookies: cfg.CookieSecure}, nil)
		return c.IsKipitid(ctx)
	}, sleep, log)
	if err != nil {
		return nil, fmt.Errorf("can't tell whether the provider is kipitid: %w", err)
	}
	if !ok {
		return disconnected()
	}
	if err := people.FillAvatarIDs(ctx); err != nil {
		return nil, err
	}
	puller := c.Puller(people, friendships)
	puller.Log = log
	log.Info("connected to kipitid: people and friends come from it")
	return puller, nil
}

// deviceKeySetting holds the key signing the known-device cookies, hex, made on first start: a restart doesn't forget
// the devices (and lock their owners out behind the per-email sign-in lock).
const deviceKeySetting = "device_key"

func deviceKey(ctx context.Context, st *sqlite.Store) ([]byte, error) {
	v, err := st.Setting(ctx, deviceKeySetting)
	if err != nil {
		return nil, err
	}
	if v == "" {
		key := make([]byte, 32)
		_, _ = rand.Read(key) // crypto/rand never fails
		v = hex.EncodeToString(key)
		if err := st.SetSetting(ctx, deviceKeySetting, v); err != nil {
			return nil, err
		}
	}
	return hex.DecodeString(v)
}

// accountOptions are the accounts module's options any use of it here needs, the leave command's too.
func accountOptions(cfg config.Config, log *slog.Logger) accounts.Options[domain.User] {
	return accounts.Options[domain.User]{Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Hasher: security.NewBcryptHasher(0), Log: log, NewID: ids.New, Name: "kipitfit", AppURL: cfg.AppURL,
		AuditRetention: cfg.AuditRetention}
}

func homeProvider(issuer string) *accounts.Provider {
	return &accounts.Provider{Name: hostOf(issuer), Issuer: issuer}
}

// wire builds the app on an open store: the use cases, the API and the web
// app behind the real-IP and security-header middleware. m is nil when media
// is off; sender delivers Web Push. Connected to kipitid, its sync runs until ctx ends.
func wire(ctx context.Context, cfg config.Config, st *sqlite.Store, m domain.MediaStore, sender domain.PushSender, log *slog.Logger) (wired, error) {
	opts := accountOptions(cfg, log)
	opts.SetupToken, opts.SetupTokenName, opts.Registration = cfg.SetupToken, "KIPITFIT_SETUP_TOKEN", cfg.RegistrationEnabled
	opts.LocalOff, opts.KeyName = cfg.LocalLoginOff, "KIPITFIT_SECRET_KEY"
	opts.AdminMFAOptional = cfg.AdminMFAOptional
	opts.Agents, opts.AgentScopes, opts.AgentDocument = st, mcp.Scopes, accountshttp.AgentDocument(cfg.AppURL)
	if v, err := passkeys.New(cfg.AppURL, "kipitfit"); err != nil {
		log.Info("passkeys off", "err", err)
	} else {
		opts.Passkeys = v
	}
	if cfg.SMTPHost != "" { // else no email
		sm, err := smtp.New(smtp.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Security: cfg.SMTPSecurity, Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword, From: cfg.SMTPFrom})
		if err != nil {
			return wired{}, err
		}
		opts.Mailer = sm
	}
	var err error
	if cfg.SecretKey == "" {
		log.Info("authenticator apps off: no KIPITFIT_SECRET_KEY to seal their keys with; passkeys still serve as a second factor")
	} else if opts.Secrets, err = security.NewSecrets(cfg.SecretKey); err != nil {
		return wired{}, err
	}
	noSecondFactor(opts, log)
	key, err := deviceKey(ctx, st)
	if err != nil {
		return wired{}, err
	}
	opts.DeviceKey = key
	ps := push.NewService(st, st, st, sender, cfg.AppURL, log)
	friendships := push.Friendships{Repo: st, Push: ps}
	puller, err := connect(ctx, cfg, st, push.Friendships{Repo: sqlite.SyncedFriendships{Store: st}, Push: ps, Links: st}, log)
	if err != nil {
		return wired{}, err
	}
	if cfg.OIDCIssuer != "" {
		opts.Home = homeProvider(cfg.OIDCIssuer)
		log.Info("OpenID Connect sign-in on", "issuer", cfg.OIDCIssuer, "local_login", !cfg.LocalLoginOff)
	}
	if puller != nil {
		opts.Kipitid = kipitid.Kipitid{Puller: puller, Links: st}
	}
	acc := accounts.New[domain.User](users.Repo{AccountRepository: st, Connected: puller != nil}, opts)
	if err := acc.InitAuth(ctx); err != nil {
		return wired{}, err
	}
	lib := librarysvc.NewService(st, st, exercisedb.Dataset{}, m, log)
	if err := lib.SyncExercises(ctx); err != nil {
		return wired{}, err
	}
	ex := exercises.NewService(st)
	rec := records.NewService(st, st, ex)
	soc := social.NewService(friendships, time.Now)
	inter := social.NewInteractions(soc, push.Interactions{InteractionRepo: st, Push: ps, Workouts: st})
	wk := workouts.NewService(st, st, st, ogimage.Renderer{}, ex, rec, soc, inter)
	rt, ms := routines.NewService(st, ex, wk), measurements.NewService(st)
	pr := programs.NewService(st, rt)
	services := httpdelivery.Services{
		Accounts:     acc,
		Users:        users.NewService(st, puller != nil),
		Exercises:    ex,
		Exports:      exports.NewService(st, importer.Writer{}, ex, rt, pr, ms),
		Imports:      imports.NewService(importer.Parser{}, st, st, ex, wk),
		Library:      lib,
		Measurements: ms,
		Programs:     pr,
		Push:         ps,
		Records:      rec,
		Routines:     rt,
		Social:       soc,
		Interactions: inter,
		Workouts:     wk,
		PasskeysOff:  opts.Passkeys == nil,
		MCP:          mcp.Handler(mcp.Services{Exercises: ex, Measurements: ms, Records: rec, Routines: rt, Workouts: wk}, cfg.Version, log),
	}
	app := wired{lib: lib, wait: func() {
		ps.Wait()
		acc.Wait()
	}}
	if puller != nil {
		// A sync, then the links kipitid didn't take yet: they need kipitid's people here first.
		app.sync = func(ctx context.Context) error {
			if err := puller.Sync(ctx); err != nil {
				return err
			}
			return acc.FinishLinks(ctx)
		}
		services.Social = kipitid.Friends{Friends: puller.Friends(soc), Local: soc, People: st.People(cfg.OIDCIssuer)}
		services.Poke = puller.Poke
		services.Picture = puller.Picture
		services.Theme = puller.Theme
		services.Kipitid = true
		go func() {
			if err := app.sync(ctx); err != nil && ctx.Err() == nil {
				log.Warn("kipitid's first sync", "err", err)
			}
			puller.Run(ctx, func(err error) { log.Warn("kipitid sync", "err", err) })
		}()
	}
	mux := http.NewServeMux()
	api := httpdelivery.New(services, cfg, log)
	mux.Handle("/api/", api)
	for _, p := range accountshttp.AgentPaths {
		mux.Handle(p, api)
	}
	mux.Handle("GET /workouts/{id}", api.WorkoutPage(web.Index()))
	spa := web.Handler()
	mux.Handle("/{$}", api.HomePage(web.Files(), spa))
	mux.HandleFunc("GET /robots.txt", api.Robots)
	mux.HandleFunc("GET /sitemap.xml", api.Sitemap)
	mux.Handle("/", spa)
	app.handler = httpdelivery.RealIP(cfg.RealIPHeader, cfg.TrustedProxies)(httpdelivery.SecureHeaders(mux, cfg.CookieSecure))
	return app, nil
}

// noSecondFactor logs, as an error, a server where admins can't open the admin pages: they need a second factor, and
// none can be set up here. kipitfit starts all the same, as kipitid does: members aren't held back. With local login
// off, admins are the provider's, and its second factor counts; with KIPITFIT_ADMIN_MFA=false they need none.
func noSecondFactor(opts accounts.Options[domain.User], log *slog.Logger) {
	if opts.Secrets == nil && opts.Passkeys == nil && !opts.LocalOff && !opts.AdminMFAOptional {
		log.Error("admins can't open the admin pages: they need a second factor and none can be set up. Set KIPITFIT_SECRET_KEY " +
			"(authenticator apps), or KIPITFIT_APP_URL at a host name over HTTPS (passkeys)")
	}
}

// hostOf is the provider's host, as the sign-in pages name it.
func hostOf(issuer string) string {
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		return u.Host
	}
	return issuer
}
