// Package lux is a small web framework: AuthCog sign-in, Firebird models with auto-migrate,
// per-model policies, cached exporters and a POST-only JSON API with generated docs.
package lux

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/dux/sl-cal/lux/cache"
	"github.com/dux/sl-cal/lux/locale"
	_ "github.com/nakagami/firebirdsql"
)

type HandlerFunc func(c *Ctx) error

type App struct {
	Config *Config
	// Exchange trades an AuthCog callback for the profile; tests replace it.
	Exchange func(ctx context.Context, realm, dest, callback string) (Profile, error)

	mux      *http.ServeMux
	db       *sql.DB
	rows     *cache.LRU   // lux's row and export cache (RowCache)
	cache    *cache.Cache // the app cache (Cache)
	models   []*schema
	byName   map[string]*schema
	byType   map[reflect.Type]*schema
	actions  map[string]*action
	users    *userSource
	debug    atomic.Bool // the verbose log (Debug)
	devRecs  devRecords  // the dev menu's recent requests
	before   []HandlerFunc
	groups   map[string]*Group // Group
	bySub    map[string]*Group // Subdomain claims by name
	anySub   *Group            // Subdomain("*")
	fallback *Group            // Default
	views    map[string]*view  // production only, filled by loadFiles
	funcs    template.FuncMap

	translations     *locale.Catalog // built by locales on first use
	translationsOnce sync.Once
	loadOnce         sync.Once
	loadErr          error
	warnedReads      sync.Map // lux.Cached names whose dependency warning is logged (deps.go)

	aead         cipher.AEAD // seals the session cookie
	csrfExempt   []string    // path prefixes
	secretParams []string    // lowercased query param names the exceptions log masks

	apiBefore []func(c *Ctx, name string, params APIParams) error // APIBefore hooks

	onMigrate, onSeed, onServe []Hook // OnMigrate, OnSeed, OnServe

	mu      sync.Mutex
	started bool
	handler http.Handler
}

// New loads config/config.yaml into cfg and connects to the database.
func New(cfg interface{ luxConfig() *Config }) (*App, error) {
	if err := LoadConfig(cfg, "config/config.yaml"); err != nil {
		return nil, err
	}
	return NewWithConfig(cfg.luxConfig())
}

// NewWithConfig builds an app from a loaded config (LoadConfig), for an app that reads the file
// itself: db.url is the Firebird database, db.max_conns caps its open connections. It checks
// that the server and the database answer, so a server that is down fails the boot, not the first
// request, and creates a database file on this machine that does not exist yet (createLocalDB).
func NewWithConfig(cfg *Config) (*App, error) {
	aead, err := sessionAEAD(cfg.Secret)
	if err != nil {
		return nil, err
	}
	if err := dialDB(cfg.DB.URL); err != nil {
		return nil, err
	}
	sqldb, err := sql.Open("firebirdsql", cfg.DB.URL)
	if err != nil {
		return nil, fmt.Errorf("config: db.url: %w", err)
	}
	sqldb.SetMaxOpenConns(int(cfg.DB.MaxConns))
	ctx, cancel := context.WithTimeout(context.Background(), dbConnectTimeout)
	defer cancel()
	if err := sqldb.PingContext(ctx); err != nil {
		created, cerr := createLocalDB(ctx, cfg.DB.URL)
		if !created || cerr != nil {
			_ = sqldb.Close()
			return nil, fmt.Errorf("lux: database: %w", errors.Join(err, cerr))
		}
	}
	appCache, err := newAppCache(cfg)
	if err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	a := &App{
		Config:   cfg,
		Exchange: exchangeProfile,
		mux:      http.NewServeMux(),
		db:       sqldb,
		rows:     cache.NewLRU(int64(cfg.Cache.MaxMB) << 20),
		cache:    appCache,
		byName:   map[string]*schema{},
		byType:   map[reflect.Type]*schema{},
		actions:  map[string]*action{},
		aead:     aead,
	}
	a.initDebug()
	return a, nil
}

// dialDB checks that the Firebird server of dbURL takes connections, for a clearer error than the
// driver's when it is not running.
func dialDB(dbURL string) error {
	u, err := url.Parse(dbURL)
	if err != nil || u.Scheme != "firebird" || u.Host == "" {
		return errors.New("config: db.url must look like firebird://user:password@host:3050/path/db.fdb")
	}
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(u.Hostname(), "3050")
	}
	conn, err := net.DialTimeout("tcp", addr, dbConnectTimeout)
	if err != nil {
		return fmt.Errorf("lux: the Firebird server at %s does not answer; is it running? (%w)", addr, err)
	}
	return conn.Close()
}

// dbConnectTimeout bounds the boot's first connection to the database.
const dbConnectTimeout = 5 * time.Second

// createLocalDB creates the database at dbURL when its server is this machine and the file does
// not exist: the first run on a db.url naming a file (Config.localDB). It reports whether it did.
func createLocalDB(ctx context.Context, dbURL string) (bool, error) {
	u, err := url.Parse(dbURL)
	if err != nil || u.Hostname() != "localhost" {
		return false, nil
	}
	if _, err := os.Stat(u.Path); !errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	db, err := sql.Open("firebirdsql_createdb", dbURL)
	if err != nil {
		return false, err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return false, err
	}
	slog.Info("lux: created the database", "file", u.Path)
	return true, nil
}

// DB runs SQL on the app's database outside a request; in a handler use c.DB, which follows
// lux.Tx.
func (a *App) DB() *Conn { return &Conn{app: a, q: a.db} }

// Close closes the database; Run does it on shutdown.
func (a *App) Close() { _ = a.db.Close() }

// NewCtx is a guest context outside any request, for seeds and jobs; wrap it in AsSystem to skip
// policies.
func (a *App) NewCtx(ctx context.Context) *Ctx {
	return &Ctx{App: a, ctx: ctx, Var: map[string]any{}, sess: &Session{}, incl: &included{}}
}

// Before adds a hook that runs before every request, static files included, after the current
// user is known: the place to fill c.Var. An error answers the request like a handler error.
func (a *App) Before(h HandlerFunc) {
	a.mustNotStart()
	a.before = append(a.before, h)
}

// Handle registers h for a Go ServeMux pattern such as "GET /p/{slug}".
func (a *App) Handle(pattern string, h HandlerFunc) {
	a.mustNotStart()
	a.mux.Handle(pattern, a.wrap(h))
}

func (a *App) Get(path string, h HandlerFunc) { a.Handle("GET "+path, h) }

func (a *App) Post(path string, h HandlerFunc) { a.Handle("POST "+path, h) }

// Match registers h on path for each of methods, space separated: Match("GET POST", "/", h).
func (a *App) Match(methods, path string, h HandlerFunc) {
	for _, m := range strings.Fields(methods) {
		a.Handle(m+" "+path, h)
	}
}

func (a *App) mustNotStart() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.started {
		panic("lux: register before Run")
	}
}

// Handler freezes registration and returns the app's handler, mounting the API, auth and static
// routes on first call.
func (a *App) Handler() http.Handler {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.handler != nil {
		return a.handler
	}
	a.started = true
	if a.users != nil {
		a.registerAuthActions()
	}
	a.mux.Handle("GET /api", a.wrap(a.serveDocs))
	a.mux.Handle("GET /api/{$}", a.wrap(a.serveDocs))
	a.mux.Handle("GET /api/openapi.json", a.wrap(a.serveOpenAPI))
	a.mux.Handle("POST /api/{model}/{action}", a.wrap(a.serveAction))
	a.mux.Handle("/api/", a.wrap(a.serveAPINotFound))
	if a.Config.Auth.Path != "" {
		a.mux.Handle("GET "+a.Config.Auth.Path, a.wrap(a.serveAuthCog))
	}
	if a.Config.Static != "" {
		if a.groups != nil {
			panic("lux: static and route groups: the static catch-all would hide every group")
		}
		// "GET /" would conflict with the method-less "/api/"; app routes stay more specific.
		files := http.FileServer(http.Dir(a.Config.Static))
		a.mux.Handle("/", a.wrap(func(c *Ctx) error {
			if c.R.Method != http.MethodGet && c.R.Method != http.MethodHead {
				c.W.Header().Set("Allow", "GET, HEAD")
				return missError(c.R, http.StatusMethodNotAllowed, "GET, HEAD")
			}
			return serveMiss(c, files)
		}))
	}
	a.handler = http.HandlerFunc(a.serve)
	return a.handler
}

type ctxKey struct{}

// serve answers GET /healthcheck and, in development, the dev menu's paths, then recovers
// panics, loads the session, checks CSRF, resolves the current user and logs the request.
func (a *App) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthcheck" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok")
		return
	}
	if a.devMenu() && a.serveDev(w, r) {
		return
	}
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w}
	c := &Ctx{App: a, W: sw, Var: map[string]any{"current_user": nil}, incl: &included{}}
	a.startDev(c, r)
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, c))
	c.R = r
	defer func() {
		// net/http removes the spill files of the request it passed in, not of this copy
		for _, req := range []*http.Request{r, c.R} {
			if req.MultipartForm != nil {
				_ = req.MultipartForm.RemoveAll()
			}
		}
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			a.fail(c, &panicError{value: p, frames: panicFrames()})
		}
		if !sw.wrote {
			sw.started(http.StatusOK) // the handler wrote nothing: the session still goes out
		}
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.code(), "ms", time.Since(start).Milliseconds())
		if c.dbg != nil {
			a.finishDev(c, r, sw.code(), time.Since(start))
		}
	}()
	c.sess = a.openSession(r)
	sw.onStart = func() { a.writeSession(w, r, c.sess) }
	a.detectLocale(c)
	if err := a.checkCSRF(c); err != nil {
		a.fail(c, err)
		return
	}
	if !a.resolveUser(c) {
		return
	}
	c.group = a.hostGroup(c)
	for _, h := range a.before {
		if err := h(c); err != nil {
			a.fail(c, err)
			return
		}
		if sw.wrote { // the hook answered (a redirect, a static file): no routing
			return
		}
	}
	a.route(c, sw)
}

// wrap adapts a HandlerFunc: a returned error goes to App.fail.
func (a *App) wrap(h HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := r.Context().Value(ctxKey{}).(*Ctx)
		if !ok {
			c = &Ctx{App: a, W: w, Var: map[string]any{}, incl: &included{}}
		}
		c.R = r
		if err := h(c); err != nil {
			a.fail(c, err)
		}
	})
}

// serveMiss runs h, turning its 404 or 405 into an *Error for App.fail; any other answer goes
// through as is.
func serveMiss(c *Ctx, h http.Handler) error {
	mw := &missWriter{ResponseWriter: c.W}
	h.ServeHTTP(mw, c.R)
	if mw.missed == 0 {
		return nil
	}
	return missError(c.R, mw.missed, c.W.Header().Get("Allow"))
}

func missError(r *http.Request, status int, allow string) *Error {
	if status == http.StatusMethodNotAllowed {
		return &Error{Status: status, Code: "method_not_allowed", Message: fmt.Sprintf("%s is not allowed on %s; use %s", r.Method, r.URL.Path, allow)}
	}
	return NotFound("no page at " + r.URL.Path)
}

// missWriter passes a response through unless its status is 404 or 405; then it drops the body
// and records the status.
type missWriter struct {
	http.ResponseWriter
	missed int
}

func (w *missWriter) WriteHeader(code int) {
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		w.missed = code
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *missWriter) Write(b []byte) (int, error) {
	if w.missed != 0 {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

// Migrate creates missing tables, columns and indexes for every registered model, then runs the
// OnMigrate steps.
func (a *App) Migrate(ctx context.Context) error {
	for _, s := range a.models {
		if err := migrate(ctx, a.DB(), s); err != nil {
			return fmt.Errorf("lux: migrate %s: %w", s.table, err)
		}
	}
	return a.runHooks(ctx, a.onMigrate)
}

// Server timeouts. The write deadline (which runs from the request headers to the end of the
// answer) stays short; a handler that needs longer, such as a slow upload, extends its own with
// http.NewResponseController(c.W), as the event stream does.
const (
	serverReadHeaderTimeout = 10 * time.Second
	serverReadTimeout       = 30 * time.Second // the whole request, body included
	serverWriteTimeout      = 60 * time.Second
	serverIdleTimeout       = 120 * time.Second // keep-alive between requests
)

// Run loads the views and locales in production, migrates (when db.migrate), runs the OnServe
// hooks and serves until SIGINT or SIGTERM, then shuts down gracefully. The row and export
// caches live in this process only, so run one app process per database.
func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer a.Close()
	if !a.Config.Dev() {
		if err := a.loadFiles(); err != nil {
			return err
		}
	}
	if a.Config.DB.Migrate {
		if err := a.Migrate(ctx); err != nil {
			return err
		}
	}
	if err := a.runHooks(ctx, a.onServe); err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              a.Config.Listen,
		Handler:           a.Handler(),
		ReadHeaderTimeout: serverReadHeaderTimeout,
		ReadTimeout:       serverReadTimeout,
		WriteTimeout:      serverWriteTimeout,
		IdleTimeout:       serverIdleTimeout,
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("lux: listening", "addr", a.Config.Listen, "env", a.Config.Env, "host", a.Config.Host)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	slog.Info("lux: shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// statusWriter records the status and runs onStart (writing the session cookie) once, right
// before the response starts.
type statusWriter struct {
	http.ResponseWriter
	status  int
	wrote   bool
	onStart func()
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.started(code)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.started(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) started(code int) {
	w.status, w.wrote = code, true
	if w.onStart != nil {
		w.onStart()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) code() int {
	if !w.wrote {
		return http.StatusOK
	}
	return w.status
}
