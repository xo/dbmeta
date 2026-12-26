package dump

import (
	"slices"
	"strconv"
	"strings"
)

// objectName names an index or a key of a table.
type objectName struct{ schema, table, name string }

// ownedIndex reports that a constraint or the product itself makes an index, so that the
// script does not write it.
func (g *generator) ownedIndex(t Table, ix Index) bool {
	return ix.Constraint != "" ||
		slices.ContainsFunc(t.Constraints, func(c Constraint) bool { return c.Name == ix.Name }) ||
		g.style.ImplicitIndex != nil && g.style.ImplicitIndex(t, ix)
}

// rename gives a new name to an index, a primary key or a unique key whose name another
// table, view, key or index of the schema has. MySQL and SQL Server name an index per table,
// and MySQL names the index of a foreign key after its column, so two tables often have an
// index of the same name. Most products refuse the second one. The new name is the name of
// the table, an underscore and the old name. See D339.
func (g *generator) rename() {
	if !g.cross {
		return
	}
	g.renamed = map[objectName]string{}
	for _, sc := range g.snap.Schemas {
		used := map[string]bool{}
		for _, t := range sc.Tables {
			used[strings.ToLower(t.Name)] = true
		}
		for _, v := range sc.Views {
			used[strings.ToLower(v.Name)] = true
		}
		take := func(table, name string) {
			to := name
			for n := 1; used[strings.ToLower(to)]; n++ {
				to = table + "_" + name
				if n > 1 {
					to += "_" + strconv.Itoa(n)
				}
			}
			used[strings.ToLower(to)] = true
			if to != name {
				g.renamed[objectName{sc.Name, table, name}] = to
			}
		}
		for _, t := range sc.Tables {
			for _, c := range t.Constraints {
				// MySQL names every primary key PRIMARY, and the script leaves that name out.
				if c.Kind == "unique" || c.Kind == "primary key" && c.Name != "PRIMARY" {
					take(t.Name, c.Name)
				}
			}
		}
		if g.style.IndexNamesPerTable {
			continue
		}
		for _, t := range sc.Tables {
			for _, ix := range t.Indexes {
				if !g.ownedIndex(t, ix) {
					take(t.Name, ix.Name)
				}
			}
		}
	}
}

// nameOf returns the name that the script gives an index or a key.
func (g *generator) nameOf(schema, table, name string) string {
	if to, ok := g.renamed[objectName{schema, table, name}]; ok {
		return to
	}
	return name
}
