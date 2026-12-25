// Package nested writes the literals of the values inside a list, a tuple or a map, which a
// driver gives as Go values. The models of ClickHouse and Cassandra share it, and each one
// adds its own brackets.
package nested

import (
	"reflect"
	"slices"
	"strings"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// Split divides the text between the brackets of a type, such as text, map<int, text>, at
// the commas that are in no bracket and no quote.
func Split(text string) []string {
	var out []string
	depth, start := 0, 0
	quoted, escaped := false, false
	for i, c := range text {
		switch {
		case escaped:
			escaped = false
		case quoted && c == '\\':
			escaped = true
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(' || c == '<':
			depth++
		case c == ')' || c == '>':
			depth--
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(text[start:i]))
			start = i + 1
		}
	}
	return append(out, strings.TrimSpace(text[start:]))
}

// List writes each element of a slice or an array. The type of the element n is types[n], or
// the only type of the list. The result is false for a value that is no list, or that
// holds an element with no literal.
func List(d dbmeta.Dialect, types []string, v any) ([]string, bool) {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	if len(types) != 1 && len(types) != rv.Len() {
		return nil, false
	}
	out := make([]string, rv.Len())
	for i := range out {
		text, ok := element(d, types[min(i, len(types)-1)], rv.Index(i))
		if !ok {
			return nil, false
		}
		out[i] = text
	}
	return out, true
}

// Map writes each pair of a map as the key, a colon and the value, in the order of the text
// of the keys, so that a dump of the same row is the same twice.
func Map(d dbmeta.Dialect, key, value string, v any) ([]string, bool) {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Map {
		return nil, false
	}
	out := make([]string, 0, rv.Len())
	for iter := rv.MapRange(); iter.Next(); {
		k, ok := element(d, key, iter.Key())
		if !ok {
			return nil, false
		}
		e, ok := element(d, value, iter.Value())
		if !ok {
			return nil, false
		}
		out = append(out, k+": "+e)
	}
	slices.Sort(out)
	return out, true
}

// element writes one value. A driver gives an element that can be NULL as a pointer or as
// an interface.
func element(d dbmeta.Dialect, typ string, rv reflect.Value) (string, bool) {
	var v any
	switch {
	case rv.Kind() == reflect.Interface && rv.IsNil(), rv.Kind() == reflect.Pointer && rv.IsNil():
	default:
		v = rv.Interface()
	}
	t, err := dump.ParseType(d, typ)
	if err != nil {
		return "", false
	}
	text, err := dump.Literal(d, t, v)
	return text, err == nil
}
