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
	_ "time/tzdata" // the image has none: a video's time is told in the trip's zone

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"
	"github.com/kipit-labs/kipitid/accounts/smtp"
	kipitidclient "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitdocs/internal/config"
	httpdelivery "github.com/kipit-labs/kipitdocs/internal/delivery/http"
	"github.com/kipit-labs/kipitdocs/internal/delivery/mcp"
	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/files"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/ocr"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitdocs/internal/usecase/documents"
	"github.com/kipit-labs/kipitdocs/internal/usecase/photos"
	"github.com/kipit-labs/kipitdocs/internal/usecase/spaces"
	"github.com/kipit-labs/kipitdocs/internal/usecase/users"
	"github.com/kipit-labs/kipitdocs/web"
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
	if len(os.Args) > 1 && os.Args[1] == "leave-kipitid" {
		run = func() error { return leaveCmd(os.Args[2:]) }
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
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

	if err := ocr.Check(); err != nil {
		return fmt.Errorf("reading documents needs tesseract and poppler-utils: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()

	app, err := wire(ctx, cfg, st, ocr.System{}, log)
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
		log.Info("kipitdocs listening", "addr", cfg.Addr, "version", version)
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
	// wait returns once the emails on their way are sent.
	wait func()
	// sync pulls kipitid's changes now, nil when not connected to it.
	sync func(context.Context) error
	// sweep removes the files of the documents gone now, rather than within a minute.
	sweep func(context.Context) error
	// settle moves the videos come to where files are kept now, rather than soon.
	settle func(context.Context) error
	// read reads the documents waiting, rather than beside.
	read func(context.Context) error
}

// connect is kipitid's sync, when cfg's provider is kipitid: the puller the accounts module's links go through.
// Nothing when the provider isn't kipitid, or there is none; an error when it can't be told (waiting for the issuer
// first), or when kipitid's sync wrote the database, so the app doesn't run on a copy of kipitid's people that no
// longer follows it.
func connect(ctx context.Context, cfg config.Config, st *sqlite.Store, log *slog.Logger) (*kipitidclient.Puller, error) {
	people := st.People(cfg.OIDCIssuer)
	// A database kipitid's sync wrote holds its people: their bans and deletions would no longer reach it.
	disconnected := func() (*kipitidclient.Puller, error) {
		if cur, err := people.Cursor(ctx); err != nil {
			return nil, err
		} else if cur != (kipitidclient.Cursor{}) {
			return nil, errors.New("this database holds kipitid's people: it runs connected to kipitid only, until it leaves it. " +
				"To leave and keep everyone, set the KIPITDOCS_OIDC_* settings back and run: " +
				"kipitdocs leave-kipitid <email of the admin to be>")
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
	puller := c.Puller(people, sqlite.SyncedFriendships{Store: st})
	puller.Log = log
	puller.CopySpaces(sqlite.SyncedSpaces{Store: st})
	log.Info("connected to kipitid: its bans, sign-outs, deletions, friendships, blocks, spaces and pictures reach kipitdocs")
	return puller, nil
}

// deviceKeySetting holds the key signing the known-device cookies, hex, made on first start: a restart doesn't forget
// the devices (and lock their owners out behind the per-email sign-in lock).
const deviceKeySetting = "device_key"

func deviceKey(ctx context.Context, st domain.SettingRepository) ([]byte, error) {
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
		Hasher: security.NewBcryptHasher(0), Log: log, NewID: ids.New, Name: "kipitdocs", AppURL: cfg.AppURL,
		AuditRetention: cfg.AuditRetention}
}

func homeProvider(issuer string) *accounts.Provider {
	return &accounts.Provider{Name: hostOf(issuer), Issuer: issuer}
}

// wire builds the app on an open store: the use cases, the API and the web app behind the real-IP and
// security-header middleware. Connected to kipitid, its sync runs until ctx ends.
func wire(ctx context.Context, cfg config.Config, st *sqlite.Store, reader domain.Reader, log *slog.Logger) (wired, error) {
	opts := accountOptions(cfg, log)
	opts.SetupToken, opts.SetupTokenName, opts.Registration = cfg.SetupToken, "KIPITDOCS_SETUP_TOKEN", cfg.RegistrationEnabled
	opts.LocalOff, opts.KeyName = cfg.LocalLoginOff, "KIPITDOCS_SECRET_KEY"
	opts.AdminMFAOptional = cfg.AdminMFAOptional
	opts.Agents, opts.AgentScopes, opts.AgentDocument = st, mcp.Scopes, accountshttp.AgentDocument(cfg.AppURL)
	if v, err := passkeys.New(cfg.AppURL, "kipitdocs"); err != nil {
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
		log.Info("authenticator apps off: no KIPITDOCS_SECRET_KEY to seal their keys with; passkeys still serve as a second factor")
	} else if opts.Secrets, err = security.NewSecrets(cfg.SecretKey); err != nil {
		return wired{}, err
	}
	noSecondFactor(opts, log)
	if opts.DeviceKey, err = deviceKey(ctx, st); err != nil {
		return wired{}, err
	}
	puller, err := connect(ctx, cfg, st, log)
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
	disk := files.Dir(cfg.FilesPath())
	var store domain.FileStore = disk
	if s := cfg.S3; s != nil {
		var err error
		if store, err = files.NewS3(files.S3Config{Endpoint: s.Endpoint, Bucket: s.Bucket, AccessKey: s.AccessKeyID,
			SecretKey: s.SecretAccessKey, Region: s.Region}, disk); err != nil {
			return wired{}, err
		}
		log.Info("documents' files in S3", "endpoint", s.Endpoint, "bucket", s.Bucket)
	}
	docs := documents.NewService(st, store, reader, domain.SystemClock{})
	pics := photos.NewService(st, store, ocr.Photos{}, domain.SystemClock{})
	services := httpdelivery.Services{Accounts: acc, Users: users.NewService(st, puller != nil), PasskeysOff: opts.Passkeys == nil,
		Documents: docs, Photos: pics, Spaces: spaces.NewService(st, domain.SystemClock{}), MCP: mcp.Handler(docs, cfg.Version, log)}
	go docs.Run(ctx, log)
	go pics.Run(ctx, log)
	app := wired{wait: acc.Wait, sweep: docs.Sweep, settle: pics.Settle, read: func(ctx context.Context) error { return docs.ReadWaiting(ctx, log) }}
	if puller != nil {
		// A sync, then the links kipitid didn't take yet: they need kipitid's people here first.
		app.sync = func(ctx context.Context) error {
			if err := puller.Sync(ctx); err != nil {
				return err
			}
			return acc.FinishLinks(ctx)
		}
		friends := social.NewService(st, time.Now)
		services.Social = kipitid.Friends{Friends: puller.Friends(friends), Local: friends, People: st.People(cfg.OIDCIssuer)}
		services.Poke = puller.Poke
		services.Picture = puller.Picture
		services.Theme = puller.Theme
		services.Kipitid = true
		services.Person = func(ctx context.Context, subject string) (domain.User, error) {
			id, err := st.People(cfg.OIDCIssuer).UserID(ctx, subject)
			if err != nil {
				return domain.User{}, err
			}
			return st.GetUser(ctx, id)
		}
		services.Spaces.Connect(puller.Spaces())
		go func() {
			if err := app.sync(ctx); err != nil && ctx.Err() == nil {
				log.Warn("kipitid's first sync", "err", err)
			}
			puller.Run(ctx, func(err error) { log.Warn("kipitid sync", "err", err) })
		}()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	api := httpdelivery.New(services, cfg, log)
	mux.Handle("/api/", api)
	for _, p := range accountshttp.AgentPaths {
		mux.Handle(p, api)
	}
	mux.Handle("/", web.Handler())
	app.handler = httpdelivery.RealIP(cfg.RealIPHeader, cfg.TrustedProxies)(httpdelivery.SecureHeaders(mux, cfg.CookieSecure))
	return app, nil
}

// noSecondFactor logs, as an error, a server where admins can't open the admin pages: they need a second factor, and
// none can be set up here. kipitdocs starts all the same, as kipitid does: members aren't held back. With local login
// off, admins are the provider's, and its second factor counts; with KIPITDOCS_ADMIN_MFA=false they need none.
func noSecondFactor(opts accounts.Options[domain.User], log *slog.Logger) {
	if opts.Secrets == nil && opts.Passkeys == nil && !opts.LocalOff && !opts.AdminMFAOptional {
		log.Error("admins can't open the admin pages: they need a second factor and none can be set up. Set KIPITDOCS_SECRET_KEY " +
			"(authenticator apps), or KIPITDOCS_APP_URL at a host name over HTTPS (passkeys)")
	}
}

// hostOf is the provider's host, as the sign-in pages name it.
func hostOf(issuer string) string {
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		return u.Host
	}
	return issuer
}
