package nested

import (
	"slices"
	"testing"
)

func TestLabels(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text      string
		backslash bool
		want      []string
	}{
		{"('a', 'b')", false, []string{"a", "b"}},
		{"('it''s, (b)', '')", false, []string{"it's, (b)", ""}},
		{`('a\', 'b')`, false, []string{`a\`, "b"}},
		{`('a' = 1, 'it\'s' = -2, 'x\\y\n'=3)`, true, []string{"a", "it's", "x\\y\n"}},
		{"()", false, nil},
		{"('a'", false, nil},
		{"('a' 'b')", false, nil},
		{"('a', b)", false, nil},
		{"('a')[]", false, nil},
	} {
		got, ok := Labels(tt.text, tt.backslash)
		if ok != (tt.want != nil) || !slices.Equal(got, tt.want) {
			t.Errorf("Labels(%q) gives %q, %v, and want %q", tt.text, got, ok, tt.want)
		}
	}
}
