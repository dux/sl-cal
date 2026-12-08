package lux

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Query selects rows of model T with no policy check, for the queries an app writes itself:
//
//	tasks, err := lux.Select[Task](c).Where("space_ref = ?", ref).OrderBy("created_at").All()
//
// Conditions are SQL with ? parameters, names unquoted (see Conn); they are joined with AND. It
// runs on c.DB(), so inside lux.Tx it sees the transaction.
type Query[T any, PT interface {
	*T
	Model
}] struct {
	c *Ctx
	q query
}

// Select starts a Query on T's table.
func Select[T any, PT interface {
	*T
	Model
}](c *Ctx) *Query[T, PT] {
	return &Query[T, PT]{c: c, q: query{s: schemaOf[T](c.App)}}
}

// Where adds a condition.
func (q *Query[T, PT]) Where(cond string, args ...any) *Query[T, PT] {
	q.q.where(cond, args...)
	return q
}

// OrderBy sets the ORDER BY expression, e.g. "start_at DESC, ref".
func (q *Query[T, PT]) OrderBy(expr string) *Query[T, PT] {
	q.q.order = expr
	return q
}

// Limit caps the rows All returns.
func (q *Query[T, PT]) Limit(n int) *Query[T, PT] {
	q.q.limit = n
	return q
}

// All is every matching row.
func (q *Query[T, PT]) All() ([]PT, error) {
	objs, err := selectModels(q.c.Context(), q.c.DB(), &q.q)
	if err != nil {
		return nil, err
	}
	return typed[T, PT](objs), nil
}

// First is the first matching row, nil when none matches.
func (q *Query[T, PT]) First() (PT, error) {
	q.q.limit = 1
	objs, err := selectModels(q.c.Context(), q.c.DB(), &q.q)
	if err != nil || len(objs) == 0 {
		return nil, err
	}
	return objs[0].(PT), nil
}

// Count is the number of matching rows; OrderBy and Limit do not apply.
func (q *Query[T, PT]) Count() (int, error) {
	var n int
	err := q.c.DB().One(q.c.Context(), "SELECT COUNT(*) FROM "+ident(q.q.s.table)+q.q.whereSQL(), q.q.args, &n)
	return n, err
}

// query is a SELECT of a schema's columns.
type query struct {
	s      *schema
	conds  []string
	args   []any
	order  string
	limit  int
	offset int
	lock   bool // FOR UPDATE WITH LOCK
}

func (q *query) where(cond string, args ...any) {
	q.conds = append(q.conds, cond)
	q.args = append(q.args, args...)
}

func (q *query) whereSQL() string {
	if len(q.conds) == 0 {
		return ""
	}
	return " WHERE (" + strings.Join(q.conds, ") AND (") + ")"
}

func (q *query) sql() string {
	var b strings.Builder
	b.WriteString("SELECT ")
	for i := range q.s.fields {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(ident(q.s.fields[i].column))
	}
	b.WriteString(" FROM ")
	b.WriteString(ident(q.s.table))
	b.WriteString(q.whereSQL())
	if q.order != "" {
		b.WriteString(" ORDER BY ")
		b.WriteString(q.order)
	}
	if q.offset > 0 {
		b.WriteString(" OFFSET " + strconv.Itoa(q.offset) + " ROWS")
	}
	if q.limit > 0 {
		b.WriteString(" FETCH FIRST " + strconv.Itoa(q.limit) + " ROWS ONLY")
	}
	if q.lock {
		b.WriteString(" FOR UPDATE WITH LOCK")
	}
	return b.String()
}

// selectModels loads the objects q selects. Each is stamped with the cache token taken before
// the query, so an export built from a row read before a concurrent update is never cached, and
// is recorded for the dependency check of a lux.Cached build.
func selectModels(ctx context.Context, db *Conn, q *query) ([]Model, error) {
	epoch := db.app.rows.Epoch()
	var out []Model
	err := db.Each(ctx, q.sql(), q.args, func(rows *sql.Rows) error {
		obj := q.s.newObject()
		if err := rows.Scan(q.s.sqlTargets(obj)...); err != nil {
			return err
		}
		obj.record().epoch = epoch
		recordRead(ctx, obj)
		out = append(out, obj)
		return nil
	})
	return out, err
}

// loadOne is an unchecked load of the first row matching cond; nil when no row matches.
func loadOne(ctx context.Context, db *Conn, s *schema, cond string, args ...any) (Model, error) {
	q := query{s: s, limit: 1}
	q.where(cond, args...)
	objs, err := selectModels(ctx, db, &q)
	if err != nil || len(objs) == 0 {
		return nil, err
	}
	return objs[0], nil
}

// loadByRef is an unchecked load of the row ref of s; nil when there is none. A string that is no
// ref matches nothing: Firebird would refuse it as a parameter longer than the ref column.
func loadByRef(ctx context.Context, db *Conn, s *schema, ref string) (Model, error) {
	if !refPattern.MatchString(ref) {
		return nil, nil
	}
	return loadOne(ctx, db, s, "ref = ?", ref)
}
