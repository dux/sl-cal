package code

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	firebirddialect "github.com/dux/bun-firebird"
	_ "github.com/nakagami/firebirdsql"
	"github.com/uptrace/bun"
)

// firebird is the Firebird database at config firebird.url, nil when the url is unset. lux keeps
// the app's own data in PostgreSQL; this is a second database next to it.
var firebird *bun.DB

// openFirebird connects to the Firebird database at url and checks that it answers, so a server
// that is not running (bin/firebird) fails the boot instead of the first query.
func openFirebird(url string) (*bun.DB, error) {
	sqldb, err := sql.Open("firebirdsql", url)
	if err != nil {
		return nil, fmt.Errorf("firebird: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("firebird: %w (is bin/firebird running?)", err)
	}
	dialect := firebirddialect.New()
	db := bun.NewDB(sqldb, dialect)
	slog.Info("firebird connected", "version", dialect.Version())
	return db, nil
}
