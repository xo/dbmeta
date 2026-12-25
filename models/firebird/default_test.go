package firebird

import (
	"database/sql"
	"testing"
)

// TestDefaultValue checks the forms of a default that a server keeps. See D335.
func TestDefaultValue(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"default ''":           "''",
		"DEFAULT   9":          "9",
		"Default\n\t'default'": "'default'",
		"default(1 + 2)":       "(1 + 2)",
		"default'x'":           "'x'",
		"= 1":                  "1",
		"='='":                 "'='",
		"default current_date": "current_date",
	} {
		if got := defaultValue(sql.Null[string]{V: in, Valid: true}); got.V != want || !got.Valid {
			t.Errorf("defaultValue(%q) = %q and %t, want %q", in, got.V, got.Valid, want)
		}
	}
	if got := defaultValue(sql.Null[string]{}); got.Valid {
		t.Errorf("an absent default is %q and not absent", got.V)
	}
}
