package dump

import "github.com/xo/dbmeta"

// Literal writes a value that a driver of d gave as a literal of d, by the type of its
// column, as [Loader.Insert] does. A model uses it for a value inside a list or a map. It
// returns [ErrBadValue] for a value that the type cannot hold.
func Literal(d dbmeta.Dialect, t Type, v any) (string, error) {
	style, err := styleOf(d)
	if err != nil {
		return "", err
	}
	l := &Loader{source: d, target: d, src: style, dst: style}
	return l.literal(loadColumn{from: t, to: t}, v, &variables{})
}
