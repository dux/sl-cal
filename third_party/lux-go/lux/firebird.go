package lux

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/dux/lux-go/lux/cache"
	"github.com/nakagami/firebirdsql"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/dialect/feature"
	bunschema "github.com/uptrace/bun/schema"
)

// IsFirebird reports which SQL backend this app uses.
func (a *App) IsFirebird() bool { return a.Config.DB.Driver == "firebird" }

func newFirebirdApp(cfg *Config) (*App, error) {
	aead, err := sessionAEAD(cfg.Secret)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse("firebird://" + strings.TrimPrefix(cfg.DB.URL, "firebird://"))
	if err != nil {
		return nil, errors.New("firebird: invalid connection settings")
	}
	options := u.Query()
	options.Set("timezone", "UTC")
	if options.Get("charset") == "" {
		options.Set("charset", "UTF8")
	}
	u.RawQuery = options.Encode()
	db, err := sql.Open("firebirdsql", u.String())
	if err != nil {
		return nil, errors.New("firebird: invalid connection settings")
	}
	db.SetMaxOpenConns(max(2, int(cfg.DB.MaxConns)))
	db.SetMaxIdleConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("firebird: connect: %w", err)
	}
	a := &App{
		Config: cfg, Exchange: exchangeProfile, mux: http.NewServeMux(),
		db: bun.NewDB(db, newFirebirdDialect()), cache: cache.New(int64(cfg.Cache.MaxMB) << 20),
		kv: &KV{firebird: db}, byName: map[string]*schema{}, byType: map[reflect.Type]*schema{},
		actions: map[string]*action{}, aead: aead, mailSlots: make(chan struct{}, mailSenders), streams: newStreamHub(),
	}
	a.db = a.db.WithQueryHook(epochHook{a.cache})
	return a, nil
}

// Bun builds the queries; this dialect supplies Firebird 3 pagination, identifiers,
// UTC timestamps and JSON text for slice/map columns instead of PostgreSQL arrays.
type firebirdDialect struct {
	bunschema.BaseDialect
	tables *bunschema.Tables
}

func newFirebirdDialect() *firebirdDialect {
	d := &firebirdDialect{}
	d.tables = bunschema.NewTables(d)
	return d
}
func (*firebirdDialect) Init(*sql.DB)       {}
func (*firebirdDialect) Name() dialect.Name { return dialect.Name(100) }
func (*firebirdDialect) Features() feature.Feature {
	return feature.CTE | feature.OffsetFetch | feature.UpdateTableAlias | feature.DeleteTableAlias
}
func (d *firebirdDialect) Tables() *bunschema.Tables { return d.tables }
func (*firebirdDialect) IdentQuote() byte            { return '"' }
func (*firebirdDialect) DefaultVarcharLen() int      { return 255 }
func (*firebirdDialect) DefaultSchema() string       { return "" }
func (*firebirdDialect) AppendSequence(b []byte, _ *bunschema.Table, _ *bunschema.Field) []byte {
	return b
}
func (d *firebirdDialect) AppendTime(b []byte, t time.Time) []byte {
	return d.AppendString(b, t.UTC().Format("2006-01-02 15:04:05.0000"))
}
func (*firebirdDialect) AppendBytes(b, data []byte) []byte {
	if data == nil {
		return append(b, "NULL"...)
	}
	b = append(b, "x'"...)
	b = hex.AppendEncode(b, data)
	return append(b, '\'')
}
func (*firebirdDialect) OnTable(t *bunschema.Table) {
	t.SQLName = bunschema.Safe(fbIdent(t.Name))
	t.SQLNameForSelects = t.SQLName
	t.SQLAlias = bunschema.Safe(fbIdent(t.Alias))
	for _, f := range t.Fields {
		f.SQLName = bunschema.Safe(fbIdent(f.Name))
		// Firebird returns unquoted result labels in upper case.
		t.FieldMap[strings.ToUpper(f.Name)] = f
	}
}
func fbIdent(s string) string { return `"` + strings.ReplaceAll(strings.ToUpper(s), `"`, `""`) + `"` }

func fbIndexName(s string) string {
	if len(s) <= 31 {
		return strings.ToUpper(s)
	}
	h := sha256.Sum256([]byte(s))
	return strings.ToUpper(s[:22] + "_" + hex.EncodeToString(h[:4]))
}

func (a *App) migrateFirebird(ctx context.Context) error {
	var n int
	err := a.db.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = 'LUX_KV'").Scan(&n)
	if err != nil {
		return err
	}
	if n == 0 {
		_, err = a.db.DB.ExecContext(ctx, `CREATE TABLE LUX_KV (KV_KEY VARCHAR(500) CHARACTER SET UTF8 NOT NULL PRIMARY KEY, KV_VALUE BLOB SUB_TYPE BINARY NOT NULL, EXPIRES_AT TIMESTAMP NOT NULL)`)
		if err != nil {
			return err
		}
	}
	for _, s := range a.models {
		if err := a.migrateFirebirdModel(ctx, s); err != nil {
			return fmt.Errorf("firebird: migrate %s: %w", s.table, err)
		}
	}
	return a.runHooks(ctx, a.onMigrate)
}

func (a *App) migrateFirebirdModel(ctx context.Context, s *schema) error {
	db := a.db.DB
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = ?", strings.ToUpper(s.table)).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		defs := make([]string, len(s.fields))
		for i := range s.fields {
			defs[i] = fbColumnDef(&s.fields[i])
		}
		if _, err := db.ExecContext(ctx, "CREATE TABLE "+fbIdent(s.table)+" ("+strings.Join(defs, ", ")+")"); err != nil {
			return err
		}
	} else {
		for i := range s.fields {
			f := &s.fields[i]
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM RDB$RELATION_FIELDS WHERE RDB$RELATION_NAME = ? AND RDB$FIELD_NAME = ?", strings.ToUpper(s.table), strings.ToUpper(f.column)).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				if _, err := db.ExecContext(ctx, "ALTER TABLE "+fbIdent(s.table)+" ADD "+fbColumnDef(f)); err != nil {
					return err
				}
			}
		}
	}
	indexes := append([]Index{}, s.indexes...)
	for _, f := range s.fields {
		if f.unique || (f.indexed && !strings.Contains(fbColumnType(&f), "BLOB")) {
			indexes = append(indexes, Index{Columns: []string{f.column}, Unique: f.unique})
		}
	}
	for _, ix := range indexes {
		name := fbIndexName(ix.name(s.table))
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM RDB$INDICES WHERE RDB$INDEX_NAME = ?", name).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			continue
		}
		cols := make([]string, len(ix.Columns))
		for i, col := range ix.Columns {
			cols[i] = fbIdent(col)
		}
		unique := ""
		if ix.Unique {
			unique = "UNIQUE "
		}
		if _, err := db.ExecContext(ctx, "CREATE "+unique+"INDEX "+fbIdent(name)+" ON "+fbIdent(s.table)+" ("+strings.Join(cols, ", ")+")"); err != nil {
			return err
		}
	}
	return nil
}

func fbColumnType(f *field) string {
	switch f.sqlType {
	case "text":
		if f.column == "ref" || strings.HasSuffix(f.column, "_ref") {
			return "VARCHAR(64) CHARACTER SET UTF8"
		}
		n := 255
		if f.max != nil {
			n = *f.max
		}
		if n > 8000 {
			return "BLOB SUB_TYPE TEXT CHARACTER SET UTF8"
		}
		return fmt.Sprintf("VARCHAR(%d) CHARACTER SET UTF8", n)
	case "timestamptz":
		return "TIMESTAMP"
	case "text[]", "double precision[]", "jsonb":
		return "BLOB SUB_TYPE TEXT CHARACTER SET UTF8"
	default:
		return f.sqlType
	}
}
func fbColumnDef(f *field) string {
	def := fbIdent(f.column) + " " + fbColumnType(f)
	if f.column == "ref" {
		return def + " PRIMARY KEY"
	}
	if f.notNull {
		value := f.def
		if f.sqlType == "text[]" || f.sqlType == "double precision[]" {
			value = "'[]'"
		}
		if f.sqlType == "timestamptz" {
			value = "CURRENT_TIMESTAMP"
		}
		def += " DEFAULT " + value + " NOT NULL"
	}
	return def
}

func firebirdUniqueColumn(s *schema, err error) (string, bool) {
	var fb *firebirdsql.FbError
	if !errors.As(err, &fb) || fb.SQLCode != -803 {
		return "", false
	}
	message := strings.ToUpper(fb.Message)
	words := strings.FieldsFunc(message, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') })
	for name, col := range s.uniques {
		for _, word := range words {
			if word == fbIndexName(name) {
				return col, true
			}
		}
	}
	return "ref", strings.Contains(message, `"REF" =`)
}

// Bind writes through database/sql so long descriptions and JSON do not hit
// Firebird 3's SQL literal/statement size limits. Bun still owns reads and savepoints.
func fbWrite(ctx context.Context, tx bun.Tx, s *schema, obj Model, columns []string, insert bool, version time.Time) (sql.Result, error) {
	v := reflect.ValueOf(obj).Elem()
	names, placeholders, sets := []string{}, []string{}, []string{}
	args := []any{}
	for _, f := range s.fields {
		if !insert {
			found := false
			for _, col := range columns {
				if col == f.column {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		fv := v.FieldByIndex(f.index)
		var value any
		if fv.Kind() != reflect.Pointer || !fv.IsNil() {
			if fv.Kind() == reflect.Pointer {
				fv = fv.Elem()
			}
			value = fv.Interface()
			if f.sqlType == "text[]" || f.sqlType == "double precision[]" || f.sqlType == "jsonb" {
				raw, err := json.Marshal(value)
				if err != nil {
					return nil, err
				}
				value = raw
			}
		}
		names = append(names, fbIdent(f.column))
		placeholders = append(placeholders, "?")
		sets = append(sets, fbIdent(f.column)+" = ?")
		args = append(args, value)
	}
	if insert {
		return tx.Tx.ExecContext(ctx, "INSERT INTO "+fbIdent(s.table)+" ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(placeholders, ", ")+")", args...)
	}
	args = append(args, obj.record().Ref, version)
	return tx.Tx.ExecContext(ctx, "UPDATE "+fbIdent(s.table)+" SET "+strings.Join(sets, ", ")+" WHERE REF = ? AND UPDATED_AT = ?", args...)
}
