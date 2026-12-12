package oracle

import (
	"database/sql"
	"strings"
	"testing"
)

func TestTrimDefault(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want sql.Null[string]
	}{
		{"number", "2000 ", sql.Null[string]{V: "2000", Valid: true}},
		{"empty string", "'' ", sql.Null[string]{V: "''", Valid: true}},
		{"bytes", []byte("'x'\n"), sql.Null[string]{V: "'x'", Valid: true}},
		{"inside quotes", "'a  ' ", sql.Null[string]{V: "'a  '", Valid: true}},
		{"leading", " 1 + 1  ", sql.Null[string]{V: " 1 + 1", Valid: true}},
		{"none", "CURRENT_TIMESTAMP", sql.Null[string]{V: "CURRENT_TIMESTAMP", Valid: true}},
		{"null", nil, sql.Null[string]{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got sql.Null[string]
			if err := trimDefault(&got).Scan(tt.in); err != nil {
				t.Fatalf("scanning %v: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDeclaredTypeLeavesOutSysAndPublic(t *testing.T) {
	sqlText := declaredType("c.data_type", "c.data_type_owner", "c.char_length",
		"c.data_length", "c.data_precision", "c.data_scale", "c.char_used", "NULL")
	want := "c.data_type_owner NOT IN ('SYS', 'PUBLIC')"
	if !strings.Contains(sqlText, want) {
		t.Errorf("the type statement does not hold %q:\n%s", want, sqlText)
	}
}

func TestDeclaredTypeSpellsAVector(t *testing.T) {
	with := declaredType("c.data_type", "c.data_type_owner", "c.char_length",
		"c.data_length", "c.data_precision", "c.data_scale", "c.char_used", "c.vector_info")
	for _, want := range []string{
		"c.data_type = 'VECTOR' AND c.vector_info IS NOT NULL",
		"REPLACE(REPLACE(c.vector_info, ',DENSE', ''), ',', ', ')",
	} {
		if !strings.Contains(with, want) {
			t.Errorf("the type statement does not hold %q:\n%s", want, with)
		}
	}
	without := declaredType("c.data_type", "c.data_type_owner", "c.char_length",
		"c.data_length", "c.data_precision", "c.data_scale", "c.char_used", "NULL")
	if strings.Contains(without, "VECTOR") {
		t.Errorf("a source with no VECTOR_INFO still reads it:\n%s", without)
	}
}
