package lux

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
)

// migrate creates the table, adds missing columns and creates indexes (tags and Indexes). It never
// drops columns or changes types; a column the model lacks is only logged. A NOT NULL column whose
// field became a pointer drops NOT NULL, and the default lux gave it as a non-pointer (so nil
// stores NULL); a default of the app's own choosing stays. Firebird has no IF NOT EXISTS, so it
// reads the system tables first.
func migrate(ctx context.Context, db *Conn, s *schema) error {
	table := ident(s.table)
	exists, err := hasRow(ctx, db, "SELECT 1 FROM rdb$relations WHERE rdb$relation_name = ?", strings.ToUpper(s.table))
	if err != nil {
		return err
	}
	if !exists {
		defs := make([]string, len(s.fields), len(s.fields)+1)
		for i := range s.fields {
			defs[i] = columnDef(&s.fields[i])
		}
		defs = append(defs, "CONSTRAINT "+ident(s.table+"_pkey")+" PRIMARY KEY ("+ident("ref")+")")
		if _, err := db.Exec(ctx, fmt.Sprintf("CREATE TABLE %s (%s)", table, strings.Join(defs, ", "))); err != nil {
			return err
		}
	}

	existing, err := columns(ctx, db, s.table)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, col := range existing {
		have[col.name] = true
		f, ok := s.byColumn[col.name]
		if !ok {
			slog.Warn("lux: column not in model", "table", s.table, "column", col.name)
			continue
		}
		if !f.notNull && !col.nullable {
			slog.Info("lux: drop not null", "table", s.table, "column", col.name)
			name := ident(col.name)
			if _, err := db.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", table, name)); err != nil {
				return err
			}
			if col.def == sqlTypes[f.goType.Elem()][1] {
				if _, err := db.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", table, name)); err != nil {
					return err
				}
			}
		}
	}
	for i := range s.fields {
		f := &s.fields[i]
		if have[f.column] {
			continue
		}
		slog.Info("lux: add column", "table", s.table, "column", f.column)
		if _, err := db.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ADD %s", table, columnDef(f))); err != nil {
			return err
		}
	}

	for i := range s.fields {
		f := &s.fields[i]
		if f.unique {
			if err := createIndex(ctx, db, s.table, Index{Columns: []string{f.column}, Unique: true}); err != nil {
				return err
			}
		}
		if f.indexed {
			if err := createIndex(ctx, db, s.table, Index{Columns: []string{f.column}}); err != nil {
				return err
			}
		}
	}
	for _, ix := range s.indexes {
		if err := createIndex(ctx, db, s.table, ix); err != nil {
			return err
		}
	}
	return nil
}

// createIndex creates ix on table unless an index of its name exists.
func createIndex(ctx context.Context, db *Conn, table string, ix Index) error {
	name := ix.name(table)
	exists, err := hasRow(ctx, db, "SELECT 1 FROM rdb$indices WHERE rdb$index_name = ?", strings.ToUpper(name))
	if err != nil || exists {
		return err
	}
	cols := make([]string, len(ix.Columns))
	for i, col := range ix.Columns {
		cols[i] = ident(col)
	}
	unique := ""
	if ix.Unique {
		unique = "UNIQUE "
	}
	_, err = db.Exec(ctx, fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", unique, ident(name), ident(table), strings.Join(cols, ", ")))
	return err
}

// column is an existing column of a migrated table.
type column struct {
	name     string // lower case, as the model names it
	nullable bool
	def      string // the default's SQL, "" for none
}

// columns reads table's columns from the system tables; Firebird keeps the default as its source
// text, "DEFAULT ”".
func columns(ctx context.Context, db *Conn, table string) ([]column, error) {
	var out []column
	err := db.Each(ctx, `SELECT TRIM(rdb$field_name), rdb$null_flag, rdb$default_source
		FROM rdb$relation_fields WHERE rdb$relation_name = ?`, []any{strings.ToUpper(table)}, func(rows *sql.Rows) error {
		var col column
		var notNull sql.NullInt64
		var def sql.NullString
		if err := rows.Scan(&col.name, &notNull, &def); err != nil {
			return err
		}
		col.name = strings.ToLower(col.name)
		col.nullable = notNull.Int64 == 0
		col.def = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(def.String), "DEFAULT "))
		out = append(out, col)
		return nil
	})
	return out, err
}

func hasRow(ctx context.Context, db *Conn, query string, args ...any) (bool, error) {
	found := false
	err := db.Each(ctx, query, args, func(*sql.Rows) error {
		found = true
		return nil
	})
	return found, err
}

// columnDef is f's column definition; Firebird wants the default before NOT NULL. The ref is
// NOT NULL, as the table's primary key needs.
func columnDef(f *field) string {
	def := ident(f.column) + " " + f.sqlType
	switch {
	case f.column == "ref":
		def += " NOT NULL"
	case f.notNull:
		def += " DEFAULT " + f.def + " NOT NULL"
	}
	return def
}

// ident is a lux name as Firebird keeps an unquoted one, upper case, quoted so that a name like a
// reserved word (position, value) still works.
func ident(name string) string { return `"` + strings.ToUpper(name) + `"` }
