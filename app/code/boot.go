// Package code is the SL Cal server: spaces shared by users, their tasks as a list and a calendar.
package code

import (
	"github.com/dux/lux-go/lux"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New builds the app on cfg.
func New(cfg *AppConfig) (*lux.App, error) {
	app, err := lux.NewWithConfig(&cfg.Config)
	if err != nil {
		return nil, err
	}
	if err := setup(app, cfg); err != nil {
		app.Close()
		return nil, err
	}
	return app, nil
}

// NewWithPool is New on a ready pool config (tests bind it to their own schema).
func NewWithPool(cfg *AppConfig, poolCfg *pgxpool.Config) (*lux.App, error) {
	app, err := lux.NewWithPoolConfig(&cfg.Config, poolCfg)
	if err != nil {
		return nil, err
	}
	if err := setup(app, cfg); err != nil {
		app.Close()
		return nil, err
	}
	return app, nil
}

// setup registers everything SL Cal adds to a fresh lux app and connects the Firebird database.
func setup(app *lux.App, cfg *AppConfig) error {
	registerModels(app)
	registerRoutes(app)
	app.OnSeed(seed)
	if cfg.Firebird.URL == "" {
		return nil
	}
	db, err := openFirebird(cfg.Firebird.URL)
	if err != nil {
		return err
	}
	firebird = db
	return nil
}

// registerModels registers every model with its generated API actions.
func registerModels(app *lux.App) {
	lux.Register[User](app, "user", lux.Only("show"))
	lux.Register[Space](app, "space", lux.Only("show"))
	lux.Register[Task](app, "task")
	lux.UseUsers[User](app, signIn)
}

// Main is bin/app: lux's serve, migrate, seed and help.
func Main() { lux.Main(boot) }

func boot() (*lux.App, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	return New(cfg)
}
