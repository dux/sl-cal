package lux

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

// fieldKind is how a field's value crosses the driver.
type fieldKind uint8

const (
	kindPlain fieldKind = iota // string, number, bool: as is
	kindTime                   // TIMESTAMP: written as UTC, its wall clock read back as UTC
	kindJSON                   // slice or map: JSON text in a BLOB SUB_TYPE TEXT
)

// sqlTargets are the scan targets of every field of obj, in column order.
func (s *schema) sqlTargets(obj Model) []any {
	v := reflect.ValueOf(obj).Elem()
	out := make([]any, len(s.fields))
	for i := range s.fields {
		f := &s.fields[i]
		fv := v.FieldByIndex(f.index)
		switch f.kind {
		case kindTime:
			out[i] = timeScanner{fv}
		case kindJSON:
			out[i] = jsonScanner{fv}
		default:
			out[i] = fv.Addr().Interface() // database/sql sets a pointer field to nil on NULL
		}
	}
	return out
}

// value is the driver value of field f of the object v: nil for a nil pointer, a time in UTC, a
// slice or map as JSON text.
func (f *field) value(v reflect.Value) (any, error) {
	fv := v.FieldByIndex(f.index)
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return nil, nil
		}
		fv = fv.Elem()
	}
	switch f.kind {
	case kindTime:
		return fv.Interface().(time.Time).UTC(), nil
	case kindJSON:
		raw, err := json.Marshal(fv.Interface())
		if err != nil {
			return nil, fmt.Errorf("lux: %s: %w", f.column, err)
		}
		return string(raw), nil
	}
	return fv.Interface(), nil
}

// timeScanner reads a TIMESTAMP into a time.Time or *time.Time field as UTC: the column has no
// zone, and the driver reads its wall clock in its own.
type timeScanner struct{ v reflect.Value }

func (s timeScanner) Scan(src any) error {
	if src == nil {
		s.v.SetZero()
		return nil
	}
	t, ok := src.(time.Time)
	if !ok {
		return fmt.Errorf("lux: can't read %T as a time", src)
	}
	t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	if s.v.Kind() == reflect.Pointer {
		s.v.Set(reflect.ValueOf(&t))
	} else {
		s.v.Set(reflect.ValueOf(t))
	}
	return nil
}

// jsonScanner decodes JSON text into a slice or map field, or a pointer to one.
type jsonScanner struct{ v reflect.Value }

func (s jsonScanner) Scan(src any) error {
	var raw []byte
	switch src := src.(type) {
	case nil:
		s.v.SetZero()
		return nil
	case string:
		raw = []byte(src)
	case []byte:
		raw = src
	default:
		return fmt.Errorf("lux: can't read %T as JSON", src)
	}
	target := s.v
	if target.Kind() == reflect.Pointer {
		target.Set(reflect.New(target.Type().Elem()))
		target = target.Elem()
	}
	return json.Unmarshal(raw, target.Addr().Interface())
}
