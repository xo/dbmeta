package cassandra

import (
	"slices"
	"strings"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
	"github.com/xo/dbmeta/models/internal/nested"
)

// The statement style of the dump. See D274, D304 and docs/DUMP.md.
//
// A keyspace is the schema. A table needs a primary key, and it has no default, no NOT NULL
// beside the key, no foreign key, no unique key and no check. An INSERT takes one row.

func init() {
	dump.RegisterStyle(dbmeta.Cassandra, dump.Style{
		Quote:             quoteIdentifier,
		Literal:           literal,
		QualifyAll:        true,
		CreateSchema:      createKeyspace,
		InlineConstraints: true,
		OrderFree:         true,
		// ORDER BY needs a partition named in WHERE, so a read of the table takes the order
		// of the tokens.
		UnorderedKey: true,
		BareUUID:     true,
		ValueLiteral: collectionLiteral,
		// The key has no name in CQL.
		AnonymousConstraints: true,
		Column:               column,
		TableOptions:         clusteringOrder,
		RefuseConstraint:     refuseConstraint,
		Binary:               func(hex string) string { return "0x" + hex },
		ZoneInTimestamps:     true,
		MaxRows:              1,
		// The driver takes a decimal as an inf.Dec only.
		NoBind: func(t dump.Type) bool { return t.Kind == dump.Decimal },
		FloatSpecial: func(v float64) (string, bool) {
			switch {
			case v != v:
				return "NaN", true
			case v > 0:
				return "Infinity", true
			}
			return "-Infinity", true
		},
	})
}

// quoteIdentifier quotes a name with double quotes. CQL keeps the case of a quoted name.
func quoteIdentifier(name string) string {
	return dbmeta.QuoteIdentifier(name, `"`, `"`)
}

// literal writes a string literal. CQL has no backslash escape.
func literal(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// collectionLiteral writes a list, a set, a map or a tuple, which the driver gives as a Go
// slice or a Go map. CQL refuses a string for each of them.
func collectionLiteral(t dump.Type, v any) (string, bool) {
	if v == nil {
		return "", false
	}
	text := strings.TrimSpace(t.Raw)
	if inner, ok := generic(text, "frozen"); ok {
		text = inner
	}
	wrap := func(parts []string, ok bool, left, right string) (string, bool) {
		return left + strings.Join(parts, ", ") + right, ok
	}
	if inner, ok := generic(text, "list"); ok {
		parts, ok := nested.List(dbmeta.Cassandra, []string{inner}, v)
		return wrap(parts, ok, "[", "]")
	}
	if inner, ok := generic(text, "set"); ok {
		parts, ok := nested.List(dbmeta.Cassandra, []string{inner}, v)
		return wrap(parts, ok, "{", "}")
	}
	if inner, ok := generic(text, "tuple"); ok {
		parts, ok := nested.List(dbmeta.Cassandra, nested.Split(inner), v)
		return wrap(parts, ok, "(", ")")
	}
	if inner, ok := generic(text, "map"); ok {
		if pair := nested.Split(inner); len(pair) == 2 {
			parts, ok := nested.Map(dbmeta.Cassandra, pair[0], pair[1], v)
			return wrap(parts, ok, "{", "}")
		}
	}
	return "", false
}

// createKeyspace makes a keyspace on one node. The client changes the replication for a
// cluster of its own.
func createKeyspace(quoted string) string {
	return "CREATE KEYSPACE " + quoted + " WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 1}"
}

// column writes the name and the type. A table of CQL has no default and no NOT NULL.
func column(c dump.Column, typeSQL string, q func(string) string, _ func(string) string) string {
	if c.Static {
		typeSQL += " STATIC"
	}
	return q(c.Name) + " " + typeSQL
}

// clusteringOrder writes the order of the clustering columns, when one of them is in
// descending order. CQL wants the columns before it in the clause too.
func clusteringOrder(t dump.Table, _ func(string) string) string {
	for _, c := range t.Constraints {
		if c.Kind != "primary key" || len(c.Descending) == 0 {
			continue
		}
		var parts []string
		for _, name := range c.Columns[c.PartitionColumns:] {
			dir := " ASC"
			if slices.Contains(c.Descending, name) {
				dir = " DESC"
			}
			parts = append(parts, quoteIdentifier(name)+dir)
		}
		return " WITH CLUSTERING ORDER BY (" + strings.Join(parts, ", ") + ")"
	}
	return ""
}

// refuseConstraint says why a constraint is not written. CQL has a primary key and nothing
// else.
func refuseConstraint(_ dump.Table, c dump.Constraint) string {
	if c.Kind == "primary key" {
		return ""
	}
	return "CQL has no " + c.Kind + ", so " + c.Name + " is not written"
}
