package lux

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Record is embedded by every model, so every object has a ref; its table tag names the model's
// table. Every other exported field is a column named by its db tag (db:"-" skips one).
//
//	type Todo struct {
//		lux.Record `table:"todos"`
//		Title string   `db:"title" lux:"required,max=200"`
//		Tags  []string `db:"tags"` // stored as JSON
//	}
type Record struct {
	Ref        string    `db:"ref"`
	CreatedAt  time.Time `db:"created_at"`
	UpdatedAt  time.Time `db:"updated_at"`
	CreatorRef string    `db:"creator_ref"`
	UpdaterRef string    `db:"updater_ref"`

	epoch  uint64  // cache token taken before this object was read; see cache.Epoch
	saving *saving // the Create or Update in progress; see Changed
}

func (r *Record) record() *Record { return r }

// Model is a struct that embeds lux.Record, exports itself in two shapes and has a policy. The
// struct is the row: it stays on the server.
type Model interface {
	record() *Record
	// Short is the object as a list item, JSON-encodable Go data: plain values and the refs of
	// what it points to, the same for every viewer. Lists and the include map carry it.
	Short(c *Ctx) (any, error)
	// Full is the object on its own (show, create, update): the short plus its long fields and
	// the shorts of the children it lists. Wrap costly parts in lux.Cached.
	Full(c *Ctx) (any, error)
	Can(c *Ctx, a Action) error
}

// Validator is optional; Create and Update run it after the tag validation.
type Validator interface {
	Validate(c *Ctx) error
}

// Index is a composite (or single column) index a model asks for with an Indexes method.
// Migrate names it <table>_<col1>_<col2>_key when Unique, else <table>_<col1>_<col2>_idx.
type Index struct {
	Columns []string
	Unique  bool
}

// Indexer is optional: the indexes a model needs besides its lux:"unique" and lux:"index" tags.
//
//	func (*Member) Indexes() []lux.Index {
//		return []lux.Index{{Columns: []string{"user_ref", "realm_ref"}, Unique: true}}
//	}
type Indexer interface {
	Indexes() []Index
}

type schema struct {
	name, table string
	typ         reflect.Type
	fields      []field // in struct order, the Record's in its place
	byColumn    map[string]*field
	indexes     []Index                                               // from Indexer
	uniques     map[string]string                                     // unique index name (upper case, as Firebird reports it) -> the column a violation is reported on
	load        func(c *Ctx, refs []string) (map[string]Model, error) // Load[T], for the include map
}

type field struct {
	name      string // Go field name
	column    string
	index     []int
	goType    reflect.Type
	kind      fieldKind
	sqlType   string
	notNull   bool
	def       string // SQL default for NOT NULL columns
	record    bool
	required  bool
	unique    bool
	indexed   bool
	email     bool
	readonly  bool
	immutable bool
	min, max  *int
	doc       string
}

var modelName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// RegisterOption changes what Register generates.
type RegisterOption func(*registerOptions)

type registerOptions struct {
	only map[string]bool // nil = every generated action
}

var crudVerbs = []string{"show", "create", "update", "delete"}

// Only limits the generated actions to the named ones: show, create, update, delete.
//
//	lux.Register[User](app, "user", "users", lux.Only("show", "update"))
func Only(actions ...string) RegisterOption {
	for _, a := range actions {
		if !contains(crudVerbs, a) {
			panic(fmt.Sprintf("lux: Only: unknown action %q (actions: %s)", a, strings.Join(crudVerbs, ", ")))
		}
	}
	return func(o *registerOptions) {
		o.only = map[string]bool{}
		for _, a := range actions {
			o.only[a] = true
		}
	}
}

// Register adds model T, named name in the API; its table is the one its lux.Record tag names.
// It generates name/show, create, update and delete.
//
//	lux.Register[Project](app, "project")
func Register[T any, PT interface {
	*T
	Model
}](app *App, name string, opts ...RegisterOption) {
	app.mustNotStart()
	if !modelName.MatchString(name) {
		panic(fmt.Sprintf("lux: model name %q must match %s", name, modelName))
	}
	if _, dup := app.byName[name]; dup {
		panic(fmt.Sprintf("lux: model %q already registered", name))
	}
	typ := reflect.TypeFor[T]()
	if _, dup := app.byType[typ]; dup {
		panic(fmt.Sprintf("lux: type %s already registered", typ.Name()))
	}
	s := buildSchema(typ, name)
	for _, other := range app.models {
		if other.table == s.table {
			panic(fmt.Sprintf("lux: table %q already registered for model %q", s.table, other.name))
		}
	}
	var o registerOptions
	for _, opt := range opts {
		opt(&o)
	}
	app.models = append(app.models, s)
	app.byName[name] = s
	app.byType[typ] = s
	s.load = func(c *Ctx, refs []string) (map[string]Model, error) {
		objs, err := Load[T, PT](c, refs)
		out := make(map[string]Model, len(objs))
		for ref, obj := range objs {
			out[ref] = obj
		}
		return out, err
	}
	registerCRUD(app, s, o)
}

// buildSchema reads the columns of typ: the embedded lux.Record's, then those of its exported
// fields, in struct order.
func buildSchema(typ reflect.Type, name string) *schema {
	recordAt, table := -1, ""
	for i := range typ.NumField() {
		if sf := typ.Field(i); sf.Anonymous && sf.Type == reflect.TypeFor[Record]() {
			recordAt, table = i, sf.Tag.Get("table")
		}
	}
	if recordAt < 0 || !modelName.MatchString(table) {
		panic(fmt.Sprintf("lux: %s must embed lux.Record with its table, e.g. lux.Record `table:\"%ss\"`", typ.Name(), name))
	}
	s := &schema{name: name, table: table, typ: typ, byColumn: map[string]*field{}, uniques: map[string]string{strings.ToUpper(table + "_pkey"): "ref"}}
	for i := range typ.NumField() {
		sf := typ.Field(i)
		if i == recordAt {
			for j := range sf.Type.NumField() {
				if rf := sf.Type.Field(j); rf.IsExported() {
					f := newField(typ.Name(), rf, rf.Tag.Get("db"), []int{i, j})
					f.record = true
					// lux owns the Record: ref, created_at and creator_ref never change, the update stamps it sets
					f.immutable = f.column != "updated_at" && f.column != "updater_ref"
					s.fields = append(s.fields, f)
				}
			}
			continue
		}
		column := sf.Tag.Get("db")
		if !sf.IsExported() || column == "-" {
			continue
		}
		s.fields = append(s.fields, newField(typ.Name(), sf, column, []int{i}))
	}
	for i := range s.fields {
		f := &s.fields[i]
		s.byColumn[f.column] = f
		if f.unique {
			s.uniques[strings.ToUpper(Index{Columns: []string{f.column}, Unique: true}.name(s.table))] = f.column
		}
	}
	if ix, ok := reflect.New(typ).Interface().(Indexer); ok {
		s.indexes = ix.Indexes()
	}
	for _, ix := range s.indexes {
		if len(ix.Columns) == 0 {
			panic(fmt.Sprintf("lux: %s.Indexes: an index needs columns", typ.Name()))
		}
		for _, col := range ix.Columns {
			f, ok := s.byColumn[col]
			if !ok {
				panic(fmt.Sprintf("lux: %s.Indexes: no column %q", typ.Name(), col))
			}
			if f.sqlType == textBlob {
				panic(fmt.Sprintf("lux: %s.Indexes: Firebird can't index the %s column %q", typ.Name(), textBlob, col))
			}
		}
		if ix.Unique {
			// a violation is reported on the last column: providers(realm_ref, name) -> name
			s.uniques[strings.ToUpper(ix.name(s.table))] = ix.Columns[len(ix.Columns)-1]
		}
	}
	return s
}

// name is the index's name on table: <table>_<col1>_<col2>_key when unique, else _idx, cut to
// the 31 bytes Firebird 3 allows in a name; a violation's constraint name matches it.
func (ix Index) name(table string) string {
	suffix := "_idx"
	if ix.Unique {
		suffix = "_key"
	}
	name := table + "_" + strings.Join(ix.Columns, "_") + suffix
	if len(name) <= maxIdent {
		return name
	}
	n := maxIdent
	for !utf8.RuneStart(name[n]) {
		n-- // never split a character
	}
	return name[:n]
}

// maxIdent is the longest name in bytes Firebird 3 takes.
const maxIdent = 31

// textBlob holds text of any length, JSON included; Firebird can't index or sort it.
const textBlob = "BLOB SUB_TYPE TEXT"

var sqlTypes = map[reflect.Type][2]string{ // Go type -> SQL type, NOT NULL default
	reflect.TypeFor[string]():         {textBlob, "''"}, // sized by stringType
	reflect.TypeFor[int]():            {"BIGINT", "0"},
	reflect.TypeFor[int64]():          {"BIGINT", "0"},
	reflect.TypeFor[int32]():          {"INTEGER", "0"},
	reflect.TypeFor[float64]():        {"DOUBLE PRECISION", "0"},
	reflect.TypeFor[bool]():           {"BOOLEAN", "FALSE"},
	reflect.TypeFor[time.Time]():      {"TIMESTAMP", "CURRENT_TIMESTAMP"},
	reflect.TypeFor[[]string]():       {textBlob, "'[]'"}, // JSON
	reflect.TypeFor[[]float64]():      {textBlob, "'[]'"}, // JSON
	reflect.TypeFor[map[string]any](): {textBlob, "'{}'"}, // JSON
}

// maxVarchar is the longest lux:"max" a string keeps as a VARCHAR; longer ones are textBlob.
const maxVarchar = 1000

// stringType is the column type of string field f: a ref (ref, *_ref) VARCHAR(64), like the
// refs refPattern allows; with lux:"max=N" up to maxVarchar, VARCHAR(N); without max but unique
// or indexed, VARCHAR(255); any other textBlob.
func stringType(f *field) string {
	switch {
	case f.column == "ref" || strings.HasSuffix(f.column, "_ref"):
		return "VARCHAR(64)"
	case f.max != nil && *f.max <= maxVarchar:
		return "VARCHAR(" + strconv.Itoa(*f.max) + ")"
	case f.max == nil && (f.unique || f.indexed):
		return "VARCHAR(255)"
	}
	return textBlob
}

// newField is the column of struct field sf at index. Column names are lower case snake: lux's
// SQL writes them in upper case, which unquoted names in an app's SQL match.
func newField(model string, sf reflect.StructField, column string, index []int) field {
	if !modelName.MatchString(column) {
		panic(fmt.Sprintf("lux: %s.%s needs a db tag naming its column in lower case snake, got %q (db:\"-\" skips it)", model, sf.Name, column))
	}
	f := field{name: sf.Name, column: column, index: index, goType: sf.Type, doc: sf.Tag.Get("doc")}
	base := sf.Type
	if base.Kind() == reflect.Pointer {
		base = base.Elem()
	} else {
		f.notNull = true
	}
	sql, ok := sqlTypes[base]
	if !ok {
		panic(fmt.Sprintf("lux: %s.%s: unsupported type %s", model, sf.Name, sf.Type))
	}
	switch base.Kind() {
	case reflect.Slice, reflect.Map:
		f.kind = kindJSON
	case reflect.Struct: // time.Time, the only struct sqlTypes has
		f.kind = kindTime
	}
	f.sqlType = sql[0]
	if f.notNull {
		f.def = sql[1]
	}
	if tag := sf.Tag.Get("lux"); tag != "" {
		for _, opt := range strings.Split(tag, ",") {
			key, val, hasVal := strings.Cut(strings.TrimSpace(opt), "=")
			switch {
			case key == "required" && !hasVal:
				f.required = true
			case key == "unique" && !hasVal:
				f.unique = true
			case key == "index" && !hasVal:
				f.indexed = true
			case key == "email" && !hasVal:
				f.email = true
			case key == "readonly" && !hasVal:
				f.readonly = true
			case key == "immutable" && !hasVal:
				f.immutable = true
			case (key == "min" || key == "max") && hasVal:
				n, err := strconv.Atoi(val)
				if err != nil {
					panic(fmt.Sprintf("lux: %s.%s: %s needs a number, got %q", model, sf.Name, key, val))
				}
				if key == "min" {
					f.min = &n
				} else {
					f.max = &n
				}
			default:
				panic(fmt.Sprintf("lux: %s.%s: unknown lux tag option %q", model, sf.Name, opt))
			}
		}
	}
	if base == reflect.TypeFor[string]() {
		f.sqlType = stringType(&f)
	}
	if (f.unique || f.indexed) && f.sqlType == textBlob {
		panic(fmt.Sprintf("lux: %s.%s: Firebird can't index a %s column", model, sf.Name, textBlob))
	}
	return f
}

// schemaOf returns the registered schema of T, panicking with the type name otherwise.
func schemaOf[T any](app *App) *schema {
	typ := reflect.TypeFor[T]()
	s, ok := app.byType[typ]
	if !ok {
		panic(fmt.Sprintf("lux: unregistered model %s", typ.Name()))
	}
	return s
}

func (a *App) schemaFor(obj Model) *schema {
	typ := reflect.TypeOf(obj).Elem()
	s, ok := a.byType[typ]
	if !ok {
		panic(fmt.Sprintf("lux: unregistered model %s", typ.Name()))
	}
	return s
}

// newObject is a zero *T of the schema's type.
func (s *schema) newObject() Model { return reflect.New(s.typ).Interface().(Model) }

// scanTargets points at every field of obj, in column order.
func (s *schema) scanTargets(obj Model) []any {
	v := reflect.ValueOf(obj).Elem()
	out := make([]any, len(s.fields))
	for i := range s.fields {
		out[i] = v.FieldByIndex(s.fields[i].index).Addr().Interface()
	}
	return out
}

// fillEmpty sets nil slices and maps of NOT NULL columns to empty ones, which would encode as
// JSON null.
func (s *schema) fillEmpty(obj Model) {
	v := reflect.ValueOf(obj).Elem()
	for i := range s.fields {
		f := &s.fields[i]
		fv := v.FieldByIndex(f.index)
		if !f.notNull || (fv.Kind() != reflect.Slice && fv.Kind() != reflect.Map) || !fv.IsNil() {
			continue
		}
		if fv.Kind() == reflect.Slice {
			fv.Set(reflect.MakeSlice(fv.Type(), 0, 0))
		} else {
			fv.Set(reflect.MakeMap(fv.Type()))
		}
	}
}

// writable fields are the ones the generated create/update actions take.
func (s *schema) writable() []*field {
	var out []*field
	for i := range s.fields {
		if f := &s.fields[i]; !f.record && !f.readonly {
			out = append(out, f)
		}
	}
	return out
}
