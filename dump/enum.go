package dump

import "strings"

// enumColumns gives the labels of an enum to each column whose type is an enum of the
// snapshot. A product that makes an enum with CREATE TYPE names it in the type of the
// column, so the text of the type alone does not say that it is one. The text stays in
// [Type.Raw], which a dump to the same product writes. See D339.
func enumColumns(schemas map[string]*Schema) {
	byName := map[string][]string{}
	for _, s := range schemas {
		for _, e := range s.Enums {
			byName[s.Name+"."+e.Name] = e.Values
			// A type on the search path has no schema in the text. The name of an enum in
			// two schemas says nothing then, so it is not looked up.
			if _, found := byName[e.Name]; found {
				byName[e.Name] = nil
			} else {
				byName[e.Name] = e.Values
			}
		}
	}
	if len(byName) == 0 {
		return
	}
	for _, s := range schemas {
		for i := range s.Tables {
			for j := range s.Tables[i].Columns {
				t := &s.Tables[i].Columns[j].Type
				name := strings.TrimSpace(t.Raw)
				for t.Kind == Array && t.Elem != nil {
					// The slice of columns can be shared, and the element is a pointer.
					elem := *t.Elem
					t.Elem = &elem
					t, name = t.Elem, strings.TrimSpace(strings.TrimSuffix(name, "[]"))
				}
				if t.Kind != Other {
					continue
				}
				if values := byName[unquoted(name)]; len(values) > 0 {
					t.Kind, t.Values = String, values
				}
			}
		}
	}
}

// unquoted takes the double quotes off each part of a name, such as public."Mood".
func unquoted(name string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(name); i++ {
		if name[i] != '"' {
			b.WriteByte(name[i])
			continue
		}
		if quoted && i+1 < len(name) && name[i+1] == '"' {
			b.WriteByte('"')
			i++
			continue
		}
		quoted = !quoted
	}
	return b.String()
}
