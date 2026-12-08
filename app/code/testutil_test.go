package code

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dux/lux-go/lux"
	"github.com/dux/lux-go/lux/luxtest"
)

// site is the test config's host; test browsers reach the test server whatever the URL says.
const site = "http://lvh.me:3000"

// testCfg is config/config.yaml's test section, loaded once by TestMain.
var testCfg *AppConfig

func TestMain(m *testing.M) {
	// config/ is relative to the repo root
	if err := os.Chdir("../.."); err != nil {
		panic(err)
	}
	// the test section is self-contained: no env secret or database
	os.Unsetenv("SECRET")
	dsn := os.Getenv("FIREBIRD_TEST_DSN")
	if dsn == "" {
		env, err := lux.ReadDotEnv()
		if err != nil {
			panic(err)
		}
		dsn = env["DB_URL"]
	}
	if dsn == "" {
		dsn = "not-configured"
	}
	os.Setenv("DB_URL", dsn)
	os.Setenv("LUX_ENV", "test")
	cfg, err := LoadConfig()
	if err != nil {
		panic(err)
	}
	testCfg = cfg
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// testApp is the full app on its own schema, migrated, with a test server.
type testApp struct {
	*lux.App
	t   *testing.T
	srv *httptest.Server
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	if testCfg.DB.URL == "not-configured" {
		t.Skip("set FIREBIRD_TEST_DSN or DB_URL in .env.local to test against Firebird")
	}
	u, err := url.Parse("firebird://" + strings.TrimPrefix(testCfg.DB.URL, "firebird://"))
	if err != nil {
		t.Fatal("invalid Firebird test DSN")
	}
	if u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		t.Fatal("tests create disposable databases on a local Firebird server only")
	}
	if err := os.MkdirAll("data", 0755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("data", "test-")
	if err != nil {
		t.Fatal(err)
	}
	dbPath, err := filepath.Abs(filepath.Join(dir, "test.fdb"))
	if err != nil {
		t.Fatal(err)
	}
	// This fresh directory guarantees the creation driver cannot overwrite an existing DB.
	u.Path = "/" + filepath.ToSlash(dbPath)
	opts := u.Query()
	opts.Set("charset", "UTF8")
	opts.Set("timezone", "UTC")
	u.RawQuery = opts.Encode()
	creator, err := sql.Open("firebirdsql_createdb", u.String())
	if err != nil {
		t.Fatal("open Firebird database creator")
	}
	creator.SetMaxOpenConns(1)
	err = creator.PingContext(t.Context())
	creator.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(dbPath); err != nil {
			t.Error(err)
		}
		if err := os.Remove(dir); err != nil {
			t.Error(err)
		}
	})
	cfg := *testCfg
	cfg.DB.URL = u.String()
	app, err := New(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	app.Get(luxtest.CSRFPath, func(c *lux.Ctx) error { return c.Text(200, c.CSRF()) })
	if err := app.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	ta := &testApp{App: app, t: t, srv: httptest.NewServer(app.Handler())}
	t.Cleanup(func() {
		ta.srv.Close()
	})
	return ta
}

// sys is a system context outside any request.
func (ta *testApp) sys() *lux.Ctx { return lux.AsSystem(ta.NewCtx(context.Background())) }

// user is the user with email, signed in once (which gives them their space).
func (ta *testApp) user(email string) *User {
	ta.t.Helper()
	u, err := signIn(ta.sys(), lux.Profile{Email: email, Name: strings.Split(email, "@")[0]})
	if err != nil {
		ta.t.Fatal(err)
	}
	return u
}

// session is a context of u, policies applied.
func (ta *testApp) session(u *User) *lux.Ctx { return lux.AsUser(ta.NewCtx(context.Background()), u) }

// space is u's own space.
func (ta *testApp) space(u *User) *Space {
	ta.t.Helper()
	s, err := defaultSpace(ta.sys(), u.Ref)
	if err != nil {
		ta.t.Fatal(err)
	}
	return s
}

// task creates a task in space as u, changed by mutate first.
func (ta *testApp) task(u *User, space *Space, name string, mutate ...func(*Task)) *Task {
	ta.t.Helper()
	t := &Task{SpaceRef: space.Ref, Name: name}
	for _, f := range mutate {
		f(t)
	}
	if err := ta.session(u).Create(t); err != nil {
		ta.t.Fatal(err)
	}
	return t
}

// browser is a test browser acting as email (the development Bearer login from localhost).
func (ta *testApp) browser(email string) *luxtest.Browser {
	b := luxtest.NewBrowser(ta.t, ta.srv)
	if email != "" {
		b.Header.Set("Authorization", "Bearer "+email)
	}
	return b
}

// mustErr fails unless err is set and its message contains want.
func mustErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want one containing %q", err, want)
	}
}

// mustPage fails unless res has status and its body every one of want.
func mustPage(t *testing.T, path string, res luxtest.Response, status int, want ...string) {
	t.Helper()
	if res.Status != status {
		t.Fatalf("GET %s = %d, want %d\n%s", path, res.Status, status, res.Body)
	}
	for _, w := range want {
		if !strings.Contains(res.Body, w) {
			t.Errorf("GET %s: no %q in the page", path, w)
		}
	}
}
