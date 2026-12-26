package dump

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/xo/dbmeta"
)

// RoutineDefinition returns the statement that creates one routine, from the row that
// [dbmeta.Functions] gives. It is the Definition of the row when the product keeps the
// statement. MySQL, MariaDB and DuckDB keep the body and the parameters apart, and Oracle keeps
// the source by line, so for these it reads the parts with one more query and builds the
// statement as a dump does.
//
// A MySQL statement does not name the database. It returns [dbmeta.ErrNotFound] for a
// routine that the product keeps no source for, such as one that is compiled. See D339.
func RoutineDefinition(ctx context.Context, m *dbmeta.Meta, db dbmeta.Queryer, f dbmeta.Function) (string, error) {
	if def := text(f.Definition); def != "" {
		return def, nil
	}
	var def string
	switch m.Dialect() {
	case dbmeta.Oracle:
		// The name is a pattern to the query, and Oracle has no escape for one, so the rows
		// of another object are left out here.
		var b strings.Builder
		for l, err := range dbmeta.Source.Each(ctx, m, db, dbmeta.Args{Schema: f.Schema, Name: f.Name, WithSystem: true}) {
			if err != nil {
				return "", fmt.Errorf("reading the source of %s.%s: %w", f.Schema, f.Name, err)
			}
			if l.Schema == f.Schema && l.Name == f.Name && l.Type == f.Kind {
				b.WriteString(l.Text)
			}
		}
		if b.Len() > 0 {
			def = "CREATE OR REPLACE " + strings.TrimSpace(b.String())
		}
	case dbmeta.MySQL, dbmeta.DuckDB:
		params, err := collect(dbmeta.RoutineParameters.Each(ctx, m, db, dbmeta.Args{Schema: f.Schema, Parent: f.Name, WithSystem: true}))
		if err != nil {
			return "", fmt.Errorf("reading the parameters of %s.%s: %w", f.Schema, f.Name, err)
		}
		params = slices.DeleteFunc(params, func(p dbmeta.RoutineParameter) bool {
			return p.Schema != f.Schema || p.Routine != f.Name || p.RoutineID.Valid && f.ID.Valid && p.RoutineID.V != f.ID.V
		})
		slices.SortStableFunc(params, func(x, y dbmeta.RoutineParameter) int { return cmp.Compare(x.Ordinal, y.Ordinal) })
		if m.Dialect() == dbmeta.MySQL {
			def, _ = mysqlRoutineStatement(f, params)
		} else {
			def, _ = duckdbMacroStatement(f, params)
		}
	default:
		if s := strings.TrimSpace(text(f.Source)); strings.HasPrefix(strings.ToLower(s), "create") {
			def = s
		}
	}
	if def == "" {
		return "", fmt.Errorf("building the definition of %s.%s, which the product keeps no source for: %w", f.Schema, f.Name, dbmeta.ErrNotFound)
	}
	return def, nil
}
