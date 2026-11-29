package dump

import (
	"fmt"
	"strings"

	"github.com/xo/dbmeta"
)

// QuoteIdentifier writes name as a quoted identifier that the server of d reads back
// as the same name. It needs no connection. A name that the product cannot carry is
// refused with [dbmeta.ErrInvalidString], which is a NUL on every product and a double
// quote on Oracle. See D311.
func QuoteIdentifier(d dbmeta.Dialect, name string) (string, error) {
	s, err := styleOf(d)
	if err != nil {
		return "", err
	}
	if strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("quoting the name of %s: %w", d, dbmeta.ErrInvalidString)
	}
	if s.QuoteIdentifierFor != nil {
		return s.QuoteIdentifierFor(name)
	}
	return s.Quote(name), nil
}

// QuoteLiteral writes v as a string literal that the server of d reads back as the same
// string. A connection is not needed, with one exception. MySQL and MariaDB read a
// backslash as an escape unless sql_mode holds NO_BACKSLASH_ESCAPES, so a value with a
// backslash needs q from [dbmeta.Dialect.Quoting], and without it the answer is
// [dbmeta.ErrQuotingUnknown]. A value with no backslash is the same in both modes.
// PostgreSQL and its relatives write a value with a backslash as E'...', which reads the
// same whatever standard_conforming_strings is. The result has no space before it, and
// psql writes one. A NUL is refused with [dbmeta.ErrInvalidString]. See D311.
func QuoteLiteral(d dbmeta.Dialect, v string, q dbmeta.Quoting) (string, error) {
	s, err := styleOf(d)
	if err != nil {
		return "", err
	}
	if strings.ContainsRune(v, 0) {
		return "", fmt.Errorf("quoting a string for %s: %w", d, dbmeta.ErrInvalidString)
	}
	if s.QuoteLiteralFor != nil {
		return s.QuoteLiteralFor(v, q)
	}
	return s.Literal(v), nil
}
