package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the phone's zone for imports, wherever the server runs

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/config"
	httpdelivery "github.com/kipit-labs/kipitfit/internal/delivery/http"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/exercisedb"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/importer"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/media"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/ogimage"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/security"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/smtp"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/webpush"
	"github.com/kipit-labs/kipitfit/internal/usecase/auth"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/exports"
	"github.com/kipit-labs/kipitfit/internal/usecase/imports"
	librarysvc "github.com/kipit-labs/kipitfit/internal/usecase/library"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/push"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
	"github.com/kipit-labs/kipitfit/web"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	run := serve
	if len(os.Args) > 1 && os.Args[1] == "pack" {
		run = func() error { return packCmd(os.Args[2:]) }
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
	handler, _, wait, err := wire(ctx, cfg, st, m, webpush.Sender{}, log)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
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
	wait()
	return err
}

// wire builds the app on an open store: the use cases, the API and the web
// app behind the real-IP and security-header middleware. m is nil when media
// is off; sender delivers Web Push. It returns the library too, for the pack import, and a wait for the pushes and
// emails on their way.
func wire(ctx context.Context, cfg config.Config, st *sqlite.Store, m domain.MediaStore, sender domain.PushSender, log *slog.Logger) (http.Handler, *librarysvc.Service, func(), error) {
	var verifier domain.PasskeyVerifier // a nil interface, not a nil *passkeys.Verifier: passkeys off
	if v, err := passkeys.New(cfg.AppURL); err != nil {
		log.Info("passkeys off", "err", err)
	} else {
		verifier = v
	}
	var mailer domain.Mailer // nil without an SMTP server: no email
	if cfg.SMTPHost != "" {
		sm, err := smtp.New(smtp.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Security: cfg.SMTPSecurity, Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword, From: cfg.SMTPFrom})
		if err != nil {
			return nil, nil, nil, err
		}
		mailer = sm
	}
	authSvc := auth.NewService(st, security.NewBcryptHasher(0), st, verifier, mailer, cfg.SetupToken, cfg.AppURL, cfg.RegistrationEnabled,
		auth.OIDC{Provider: cfg.OIDCProvider(), LocalOff: cfg.LocalLoginOff}, log)
	if cfg.OIDCIssuer != "" {
		log.Info("OpenID Connect sign-in on", "issuer", cfg.OIDCIssuer, "local_login", !cfg.LocalLoginOff)
	}
	if err := authSvc.InitAuth(ctx); err != nil {
		return nil, nil, nil, err
	}
	lib := librarysvc.NewService(st, st, exercisedb.Dataset{}, m, log)
	if err := lib.SyncExercises(ctx); err != nil {
		return nil, nil, nil, err
	}
	ex := exercises.NewService(st)
	rec := records.NewService(st, st, ex)
	ps := push.NewService(st, st, st, sender, cfg.AppURL, log)
	// The social rules write through these, which push kudos, comments and friend requests once stored.
	soc := social.NewService(push.Friendships{Repo: st, Push: ps}, time.Now)
	inter := social.NewInteractions(soc, push.Interactions{InteractionRepo: st, Push: ps, Workouts: st})
	wk := workouts.NewService(st, st, st, ogimage.Renderer{}, ex, rec, soc, inter)
	rt, ms := routines.NewService(st, ex, wk), measurements.NewService(st)
	mux := http.NewServeMux()
	api := httpdelivery.New(httpdelivery.Services{
		Auth:         authSvc,
		Exercises:    ex,
		Exports:      exports.NewService(st, importer.Writer{}, ex, rt, ms),
		Imports:      imports.NewService(importer.Parser{}, st, st, ex, wk),
		Library:      lib,
		Measurements: ms,
		Push:         ps,
		Records:      rec,
		Routines:     rt,
		Social:       soc,
		Interactions: inter,
		Workouts:     wk,
	}, cfg, log)
	mux.Handle("/api/", api)
	mux.Handle("GET /workouts/{id}", api.WorkoutPage(web.Index()))
	mux.Handle("/", web.Handler())
	return httpdelivery.RealIP(cfg.RealIPHeader, cfg.TrustedProxies)(httpdelivery.SecureHeaders(mux, cfg.CookieSecure)), lib, func() {
		ps.Wait()
		authSvc.Wait()
	}, nil
}
