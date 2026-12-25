package questdb

import (
	"strconv"
	"strings"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// The type functions of the dump. See D274, D302 and docs/DUMP.md.
//
// The model gives the type as QuestDB names it, such as SYMBOL or DECIMAL(8,2). The names
// that the wire protocol of PostgreSQL gives are read too, because a snapshot that
// an older release of this package wrote has them. See D338.

func init() {
	dump.RegisterTypes(dbmeta.QuestDB, dump.Types{Parse: parseType, Render: renderType, Text: "varchar"})
}

// parseType reads the data_type of the model.
func parseType(text string) (dump.Type, error) {
	// The brackets of a GEOHASH hold a number and a unit, such as 5c.
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "geohash(") {
		return dump.Type{Kind: dump.String}, nil
	}
	s, err := dump.ParseSpec(text)
	if err != nil {
		return dump.Type{}, err
	}
	t := scalarType(s)
	for range s.Arrays {
		elem := t
		t = dump.Type{Kind: dump.Array, Elem: &elem}
	}
	return t, nil
}

// scalarType reads a type with no array.
func scalarType(s dump.Spec) dump.Type {
	switch s.Key() {
	case "boolean":
		return dump.Type{Kind: dump.Boolean}
	case "byte":
		return dump.Type{Kind: dump.Integer, Bits: 8}
	case "short", "smallint":
		return dump.Type{Kind: dump.Integer, Bits: 16}
	case "int", "integer":
		return dump.Type{Kind: dump.Integer, Bits: 32}
	case "long", "bigint":
		return dump.Type{Kind: dump.Integer, Bits: 64}
	case "float", "real":
		return dump.Type{Kind: dump.Float, Bits: 32}
	case "double", "double precision":
		return dump.Type{Kind: dump.Float, Bits: 64}
	case "decimal":
		t := dump.Type{Kind: dump.Decimal}
		if len(s.Args) == 2 {
			t.Precision, t.Scale = s.Args[0], s.Args[1]
		}
		return t
	case "varchar", "string", "symbol", "char", "ipv4", "long256", "character varying", "character", "text":
		return dump.Type{Kind: dump.String}
	case "uuid":
		return dump.Type{Kind: dump.UUID}
	case "date":
		// A DATE holds a time of day too, to the millisecond.
		return dump.Type{Kind: dump.LocalTimestamp, Precision: 3}
	case "timestamp", "timestamp without time zone":
		return dump.Type{Kind: dump.LocalTimestamp, Precision: 6}
	case "timestamp_ns":
		return dump.Type{Kind: dump.LocalTimestamp, Precision: 9}
	case "binary", "bytea":
		return dump.Type{Kind: dump.Binary}
	}
	return dump.Type{Kind: dump.Other}
}

// renderType writes a type in QuestDB. Its BOOLEAN, BYTE and SHORT have no NULL, so a
// NULL is written as false or 0, and that is Lossy. Its INT and LONG use the least
// value as NULL, so that one value is NULL. It has no time, no interval, no JSON and
// no binary literal, so a column of those kinds has no equivalent and takes the Text
// level when the client allows it.
func renderType(t dump.Type) (dump.Rendering, error) {
	exact := func(sql string) (dump.Rendering, error) {
		return dump.Rendering{SQL: sql}, nil
	}
	lossy := func(sql, note string) (dump.Rendering, error) {
		return dump.Rendering{SQL: sql, Level: dump.Lossy, Note: note}, nil
	}
	switch t.Kind {
	case dump.Boolean:
		return lossy("boolean", "QuestDB has no NULL for a boolean, so a NULL is written as false")
	case dump.Integer:
		return integerType(t)
	case dump.Float:
		if t.Bits == 32 {
			return exact("float")
		}
		return exact("double")
	case dump.Decimal:
		if t.Precision == 0 {
			return dump.UnboundedDecimal("double"), nil
		}
		if t.Precision > maxDecimalPrecision {
			return dump.Rendering{}, dump.ErrNoEquivalent
		}
		return exact("decimal(" + strconv.Itoa(t.Precision) + "," + strconv.Itoa(t.Scale) + ")")
	case dump.String:
		return exact("varchar")
	case dump.Date:
		return exact("date")
	case dump.LocalTimestamp, dump.Timestamp:
		if t.Precision > 6 {
			return exact("timestamp_ns")
		}
		return exact("timestamp")
	case dump.UUID:
		return exact("uuid")
	}
	return dump.Rendering{}, dump.ErrNoEquivalent
}

// maxDecimalPrecision is the most digits of a DECIMAL.
const maxDecimalPrecision = 76

// integerType names the smallest type that holds every value of the integer.
// QuestDB has no unsigned integer, so an unsigned one takes the next size up, and an
// unsigned 64 bit integer is a decimal of 20 digits.
func integerType(t dump.Type) (dump.Rendering, error) {
	bits := t.Bits
	if bits == 0 {
		bits = 32
	}
	short := dump.Rendering{SQL: "short", Level: dump.Lossy, Note: "QuestDB has no NULL for a short, so a NULL is written as 0"}
	if t.Unsigned {
		switch bits {
		case 8:
			return short, nil
		case 16:
			return dump.Rendering{SQL: "int"}, nil
		case 32:
			return dump.Rendering{SQL: "long"}, nil
		}
		return dump.Rendering{SQL: "decimal(20,0)"}, nil
	}
	switch bits {
	case 8:
		return dump.Rendering{SQL: "byte", Level: dump.Lossy, Note: "QuestDB has no NULL for a byte, so a NULL is written as 0"}, nil
	case 16:
		return short, nil
	case 32:
		return dump.Rendering{SQL: "int"}, nil
	}
	return dump.Rendering{SQL: "long"}, nil
}
