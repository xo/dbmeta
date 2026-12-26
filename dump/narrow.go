package dump

import (
	"slices"
	"strings"

	"github.com/xo/dbmeta"
)

// usedNames collects the texts of the objects that a snapshot keeps, and says which names
// they hold. It does not tell two objects of one name apart, so a name in two schemas
// keeps both. A snapshot can hold an object too many and never one too few.
type usedNames struct {
	names map[string]bool
	texts []string
}

func (w *usedNames) add(texts ...string) {
	for _, text := range texts {
		if text == "" {
			continue
		}
		for name := range identifiers(text) {
			w.names[name] = true
		}
		w.texts = append(w.texts, strings.ToLower(text))
	}
}

// has reports whether a text holds the name of an object. A name that is not one word,
// such as "my type", is looked for in the texts themselves.
func (w *usedNames) has(name string) bool {
	name = strings.ToLower(name)
	if name == "" || w.names[name] {
		return name != ""
	}
	if parts := identifiers(name); len(parts) == 1 && parts[name] {
		return false
	}
	return slices.ContainsFunc(w.texts, func(text string) bool { return strings.Contains(text, name) })
}

func (w *usedNames) columns(columns []Column) {
	for _, c := range columns {
		w.add(c.Type.Raw, c.OnUpdate, c.Collation)
		if c.Default != nil && !c.DefaultLiteral {
			w.add(*c.Default)
		}
	}
}

func (w *usedNames) indexes(indexes []Index) {
	for _, x := range indexes {
		w.add(x.Definition, x.Predicate)
		for _, c := range x.Columns {
			w.add(c.Expression)
		}
	}
}

func (w *usedNames) triggers(triggers []Trigger) {
	for _, t := range triggers {
		w.add(t.Definition)
	}
}

func (w *usedNames) table(t *Table) {
	w.add(t.Definition, t.OfType, t.Options)
	w.columns(t.Columns)
	for _, c := range t.Constraints {
		w.add(c.Definition)
	}
	w.indexes(t.Indexes)
	w.triggers(t.Triggers)
	for _, p := range t.Policies {
		w.add(p.Using, p.WithCheck)
	}
	if t.Partitioning != nil {
		w.add(t.Partitioning.Expression, t.Partitioning.SubKey, t.Partitioning.Scheme)
	}
	if t.PartitionOf != nil {
		w.add(t.PartitionOf.Bound)
	}
}

func (w *usedNames) view(v *View) {
	w.add(v.Definition, v.Options)
	w.indexes(v.Indexes)
	w.triggers(v.Triggers)
}

// object is an object that a snapshot keeps when a text names it, with the texts of its
// own. A range type has two names, because its multirange type is made with it.
type object struct {
	names []string
	add   func(w *usedNames)
}

// objects lists the objects of the schema that a table can use.
func (s *Schema) objects() []object {
	var out []object
	give := func(add func(w *usedNames), names ...string) { out = append(out, object{names, add}) }
	for _, d := range s.Domains {
		give(func(w *usedNames) {
			w.add(d.Type, d.Constraints, d.Collation)
			if d.Default != nil {
				w.add(*d.Default)
			}
		}, d.Name)
	}
	for _, r := range s.Ranges {
		give(func(w *usedNames) { w.add(r.Subtype, r.Canonical, r.SubtypeDiff) }, r.Name, r.Multirange)
	}
	for _, c := range s.Composites {
		give(func(w *usedNames) { w.columns(c.Columns) }, c.Name)
	}
	for _, c := range s.Collections {
		give(func(w *usedNames) { w.add(c.Element) }, c.Name)
	}
	for i := range s.TableTypes {
		give(func(w *usedNames) { w.table(&s.TableTypes[i]) }, s.TableTypes[i].Name)
	}
	for _, y := range s.Synonyms {
		give(func(w *usedNames) { w.add(y.Target) }, y.Name)
	}
	for _, r := range s.Routines {
		give(func(w *usedNames) { w.add(r.Arguments, r.ResultType, r.Definition) }, r.Name)
	}
	return out
}

// narrow leaves out of the snapshot what its tables and views do not use, for a read
// that names tables. It keeps an object that a table or a view names, in the type of a
// column, a default, a check, an index, a trigger, a policy or the text of a view, and
// an object that one of these names in turn. An extension stays, because the catalog
// does not say which operators and operator classes it owns. It returns the names that
// the snapshot uses. See D340.
func (s *Snapshot) narrow() *usedNames {
	w := &usedNames{names: map[string]bool{}}
	tables, columns := map[tableKey]bool{}, map[string]bool{}
	var objects []object
	for i := range s.Schemas {
		sc := &s.Schemas[i]
		for j := range sc.Tables {
			t := &sc.Tables[j]
			w.table(t)
			tables[tableKey{sc.Name, t.Name}] = true
			for _, c := range t.Columns {
				columns[bareName(sc.Name+"."+t.Name+"."+c.Name)] = true
			}
		}
		for j := range sc.Views {
			w.view(&sc.Views[j])
		}
		objects = append(objects, sc.objects()...)
	}
	for changed := true; changed; {
		changed = false
		objects = slices.DeleteFunc(objects, func(o object) bool {
			if !slices.ContainsFunc(o.names, w.has) {
				return false
			}
			o.add(w)
			changed = true
			return true
		})
	}
	for i := range s.Schemas {
		sc := &s.Schemas[i]
		sc.Enums = slices.DeleteFunc(sc.Enums, func(v Enum) bool { return !w.has(v.Name) })
		sc.Domains = slices.DeleteFunc(sc.Domains, func(v Domain) bool { return !w.has(v.Name) })
		sc.Ranges = slices.DeleteFunc(sc.Ranges, func(v RangeType) bool { return !w.has(v.Name) && !w.has(v.Multirange) })
		sc.Composites = slices.DeleteFunc(sc.Composites, func(v Composite) bool { return !w.has(v.Name) })
		sc.Collections = slices.DeleteFunc(sc.Collections, func(v Collection) bool { return !w.has(v.Name) })
		sc.XMLSchemas = slices.DeleteFunc(sc.XMLSchemas, func(v XMLSchema) bool { return !w.has(v.Name) })
		sc.TableTypes = slices.DeleteFunc(sc.TableTypes, func(v Table) bool { return !w.has(v.Name) })
		sc.Synonyms = slices.DeleteFunc(sc.Synonyms, func(v Synonym) bool { return !w.has(v.Name) })
		sc.Routines = slices.DeleteFunc(sc.Routines, func(v Routine) bool { return !w.has(v.Name) })
		// The log of a table goes with the table, and an event belongs to no table.
		sc.Logs = slices.DeleteFunc(sc.Logs, func(v MaterializedViewLog) bool { return !tables[tableKey{sc.Name, v.Master}] })
		sc.Events = nil
		sc.Sequences = slices.DeleteFunc(sc.Sequences, func(v Sequence) bool {
			// The counter of a table of SQLite has the name of the table.
			owned := columns[bareName(v.OwnedBy)] || s.Dialect == string(dbmeta.SQLite3) && tables[tableKey{sc.Name, v.Name}]
			return !owned && (v.Identity || !w.has(v.Name))
		})
		for j := range sc.Sequences {
			// The table that owns the sequence is not in the snapshot, so no statement can name it.
			if q := &sc.Sequences[j]; !columns[bareName(q.OwnedBy)] {
				q.OwnedBy = ""
			}
		}
	}
	s.EventTriggers = nil
	s.PartitionSchemes = slices.DeleteFunc(s.PartitionSchemes, func(v PartitionScheme) bool { return !w.has(v.Name) })
	s.PartitionFunctions = slices.DeleteFunc(s.PartitionFunctions, func(v PartitionFunction) bool {
		return !slices.ContainsFunc(s.PartitionSchemes, func(p PartitionScheme) bool { return p.Function == v.Name })
	})
	s.Schemas = slices.DeleteFunc(s.Schemas, func(v Schema) bool {
		return v.empty() && !slices.ContainsFunc(s.Extensions, func(e Extension) bool { return e.Schema == v.Name })
	})
	return w
}

// holds reports whether the snapshot has an object that is not a table or a view.
func (s *Snapshot) holds(schema, name string) bool {
	return slices.ContainsFunc(s.Schemas, func(sc Schema) bool {
		return sc.Name == schema &&
			(slices.ContainsFunc(sc.Sequences, func(v Sequence) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.Enums, func(v Enum) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.Domains, func(v Domain) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.Ranges, func(v RangeType) bool { return v.Name == name || v.Multirange == name }) ||
				slices.ContainsFunc(sc.Composites, func(v Composite) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.Collections, func(v Collection) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.XMLSchemas, func(v XMLSchema) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.TableTypes, func(v Table) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.Synonyms, func(v Synonym) bool { return v.Name == name }) ||
				slices.ContainsFunc(sc.Routines, func(v Routine) bool { return v.Name == name }))
	})
}

// bareName takes the double quotes off a name with its schema.
func bareName(name string) string { return strings.ReplaceAll(name, `"`, "") }
