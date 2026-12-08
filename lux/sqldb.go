package lux

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Conn runs SQL with ? parameters on the app's database or, inside lux.Tx, on its transaction.
// Every statement goes to the request's debug log (and the verbose log when it is on).
//
// Names in SQL a caller writes are unquoted: Firebird reads them in upper case, which is how lux
// creates its tables and columns. A column named like a reserved word (position, value) needs
// quotes in upper case: "POSITION".
type Conn struct {
	app *App
	q   querier // *sql.DB, or the *sql.Tx of lux.Tx
}

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Exec runs a statement that returns no rows.
func (d *Conn) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	start := time.Now()
	args = bindArgs(args)
	res, err := d.q.ExecContext(ctx, query, args...)
	var n int64
	if err == nil {
		n, _ = res.RowsAffected()
	}
	d.app.logSQL(ctx, query, args, start, n, err)
	return res, err
}

// Each runs a query and calls scan for every row, with the rows positioned on it.
func (d *Conn) Each(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	start := time.Now()
	args = bindArgs(args)
	var n int64
	err := d.each(ctx, query, args, func(rows *sql.Rows) error {
		n++
		return scan(rows)
	})
	d.app.logSQL(ctx, query, args, start, n, err)
	return err
}

func (d *Conn) each(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := d.q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// One runs a query and scans its first row into dest; sql.ErrNoRows when there is none.
func (d *Conn) One(ctx context.Context, query string, args []any, dest ...any) error {
	found := false
	err := d.Each(ctx, query, args, func(rows *sql.Rows) error {
		if found {
			return nil
		}
		found = true
		return rows.Scan(dest...)
	})
	if err == nil && !found {
		return sql.ErrNoRows
	}
	return err
}

// bindArgs passes times as UTC: a Firebird TIMESTAMP has no zone and the driver writes the wall
// clock it is given. It copies args only when one is a time.
func bindArgs(args []any) []any {
	var out []any
	for i, a := range args {
		if t, ok := a.(time.Time); ok {
			if out == nil {
				out = slices.Clone(args)
			}
			out[i] = t.UTC()
		}
	}
	if out == nil {
		return args
	}
	return out
}

// logSQL adds a statement to its request's debugLog, or prints it when it ran outside a request
// (a seed) while the verbose log is on. The text has the parameters filled in, so the profile can
// tell identical runs apart.
func (a *App) logSQL(ctx context.Context, query string, args []any, start time.Time, rows int64, err error) {
	var d *debugLog
	if c, ok := ctx.Value(ctxKey{}).(*Ctx); ok {
		d = c.dbg
	}
	if d == nil && !a.Debug() {
		return
	}
	q := strings.Join(strings.Fields(inlineArgs(query, args)), " ")
	if len(q) > maxDebugSQL {
		q = fmt.Sprintf("%s ... (%d bytes)", q[:maxDebugSQL], len(q))
	}
	l := debugLine{kind: "sql", dur: time.Since(start), text: q, at: sqlCaller(), rows: rows}
	l.fill, _ = ctx.Value(cacheFillKey{}).(string)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		l.err = err.Error()
	}
	if d != nil {
		d.add(l)
	} else {
		writeDebug(l.String() + "\n")
	}
}

// inlineArgs is query with each ? outside a quoted string or name replaced by its argument as a
// SQL literal, for the logs only.
func inlineArgs(query string, args []any) string {
	if len(args) == 0 {
		return query
	}
	var b strings.Builder
	n := 0
	var quote byte
	for i := range len(query) {
		ch := query[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == '?' && n < len(args):
			b.WriteString(literal(args[n]))
			n++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func literal(v any) string {
	switch v := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(v, "'", "''") + "'"
	case []byte:
		return "X'" + hex.EncodeToString(v) + "'"
	case time.Time:
		return v.Format("'2006-01-02 15:04:05.0000'")
	case bool:
		return strings.ToUpper(strconv.FormatBool(v))
	}
	return fmt.Sprint(v)
}
