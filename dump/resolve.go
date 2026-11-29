package dump

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/xo/dbmeta"
)

// ErrAmbiguous is the ambiguous name error. An unqualified name matches tables in
// more than one schema, and the product has no search order that the model reads.
const ErrAmbiguous Error = "ambiguous table name"

// ResolveTable finds the schema and the name of the table that a name means, as the
// database finds it. schema is empty for an unqualified name. The names are the
// names as the catalog holds them, so a client folds the case of a name that is not
// quoted first, which [dbmeta.Dialect.FoldIdentifier] does.
//
// With a schema, the table must be in it. Without one, the search path decides on a
// product that has one, which is PostgreSQL and DuckDB, and the schema of the
// session decides on the rest. SQLite looks in temp and then in main, SQL Server
// looks in the schema of the user and then in dbo, and Oracle looks at the schema of
// the session and then at the synonyms of it and of PUBLIC. It returns
// [dbmeta.ErrNotFound] for a table that nothing resolves, and [ErrAmbiguous] when
// the name matches more than one table and the model has no rule to choose. See D310.
func ResolveTable(ctx context.Context, m *dbmeta.Meta, db dbmeta.Queryer, schema, table string) (resolvedSchema, resolvedTable string, err error) {
	if table == "" {
		return "", "", fmt.Errorf("resolving no table name: %w", dbmeta.ErrNotFound)
	}
	// The queries take the name as a pattern, and a product that has no escape in LIKE
	// reads a backslash as a character, so the name goes in as it is and the rows are
	// held to it below.
	a := dbmeta.Args{Name: table, WithSystem: true}
	if schema != "" {
		a.Schema = schema
	}
	rows, err := collect(dbmeta.Tables.Each(ctx, m, db, a))
	if err != nil {
		return "", "", fmt.Errorf("reading the tables named %s: %w", table, err)
	}
	rows = slices.DeleteFunc(rows, func(t dbmeta.Table) bool {
		return t.Name != table || schema != "" && t.Schema != schema
	})
	if schema != "" {
		if len(rows) > 0 {
			return rows[0].Schema, rows[0].Name, nil
		}
		return resolveSynonym(ctx, m, db, schema, table)
	}
	// A product with a search path says which of the tables it finds first.
	var seen bool
	var visible []dbmeta.Table
	for _, t := range rows {
		if t.Visible.Valid {
			seen = true
			if t.Visible.V {
				visible = append(visible, t)
			}
		}
	}
	if seen {
		switch len(visible) {
		case 0:
			return "", "", fmt.Errorf("the table %s is not on the search path: %w", table, dbmeta.ErrNotFound)
		case 1:
			return visible[0].Schema, visible[0].Name, nil
		}
		// Both temp and the default database are on the path of DuckDB, and temp
		// is looked in first.
		for _, t := range visible {
			if t.Catalog == "temp" || t.Schema == "temp" {
				return t.Schema, t.Name, nil
			}
		}
		return visible[0].Schema, visible[0].Name, nil
	}
	current, err := currentSchema(ctx, m, db)
	if err != nil {
		return "", "", err
	}
	order := []string{current}
	switch m.Dialect() {
	case dbmeta.SQLite3:
		order = []string{"temp", "main"}
	case dbmeta.SQLServer:
		order = []string{current, "dbo"}
	}
	for _, name := range order {
		if i := slices.IndexFunc(rows, func(t dbmeta.Table) bool { return name != "" && t.Schema == name }); i >= 0 {
			return rows[i].Schema, rows[i].Name, nil
		}
	}
	if s, t, err := resolveSynonym(ctx, m, db, current, table); err == nil {
		return s, t, nil
	} else if !errors.Is(err, dbmeta.ErrNotFound) {
		return "", "", err
	}
	if m.Dialect() == dbmeta.Oracle || m.Dialect() == dbmeta.SQLServer || m.Dialect() == dbmeta.MySQL || m.Dialect() == dbmeta.SQLite3 {
		// The product looks in these schemas and nowhere else.
		return "", "", fmt.Errorf("the table %s is not in the schema %s: %w", table, current, dbmeta.ErrNotFound)
	}
	switch len(rows) {
	case 0:
		return "", "", fmt.Errorf("no table is named %s: %w", table, dbmeta.ErrNotFound)
	case 1:
		return rows[0].Schema, rows[0].Name, nil
	}
	return "", "", fmt.Errorf("%d tables are named %s: %w", len(rows), table, ErrAmbiguous)
}

// currentSchema reads the schema that an unqualified name resolves in, or the empty
// string for a product that answers none.
func currentSchema(ctx context.Context, m *dbmeta.Meta, db dbmeta.Queryer) (string, error) {
	row, ok, err := dbmeta.First(dbmeta.CurrentSchema.Each(ctx, m, db, dbmeta.Args{}))
	switch {
	case errors.Is(err, dbmeta.ErrNotSupported), errors.Is(err, dbmeta.ErrVersionTooOld):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("reading the current schema: %w", err)
	case !ok:
		return "", nil
	}
	return row.Name, nil
}

// resolveSynonym follows the synonym that names the table, for a product that has
// them. It looks in the given schema and in PUBLIC, and the target must be a table of
// the same database.
func resolveSynonym(ctx context.Context, m *dbmeta.Meta, db dbmeta.Queryer, schema, table string) (string, string, error) {
	if dbmeta.Synonyms.Support(m) != dbmeta.Supported {
		return "", "", fmt.Errorf("no table is named %s: %w", table, dbmeta.ErrNotFound)
	}
	syns, err := collect(dbmeta.Synonyms.Each(ctx, m, db, dbmeta.Args{Name: table, WithSystem: true}))
	if err != nil {
		return "", "", fmt.Errorf("reading the synonyms named %s: %w", table, err)
	}
	for _, owner := range []string{schema, "PUBLIC"} {
		for _, s := range syns {
			if s.Name != table || s.Schema != owner || s.TargetDatabase.Valid || s.TargetServer.Valid || !s.TargetSchema.Valid {
				continue
			}
			found, err := collect(dbmeta.Tables.Each(ctx, m, db, dbmeta.Args{Schema: s.TargetSchema.V, Name: s.Target, WithSystem: true}))
			if err != nil {
				return "", "", fmt.Errorf("reading the table %s.%s: %w", s.TargetSchema.V, s.Target, err)
			}
			for _, t := range found {
				if t.Schema == s.TargetSchema.V && t.Name == s.Target {
					return t.Schema, t.Name, nil
				}
			}
		}
	}
	return "", "", fmt.Errorf("no table is named %s: %w", table, dbmeta.ErrNotFound)
}
