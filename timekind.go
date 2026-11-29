package dbmeta

import (
	"database/sql"
	"strings"
)

// TimeKind says what a column holds when it holds a date or a time. A client
// prints each kind in one form for every dialect, as psql prints it, and the
// driver reports the same value as a [time.Time] for all of them.
type TimeKind uint8

// The kinds. The zero value is none, which [Dialect.TimeKind] returns for a
// column that is not one of the five, and for a dialect that records nothing.
const (
	// TimeDate is a date with no time, such as 2026-11-29.
	TimeDate TimeKind = iota + 1
	// TimeOfDay is a time with no date and no zone, such as 14:48:35.
	TimeOfDay
	// TimeOfDayZone is a time with no date and a zone offset.
	TimeOfDayZone
	// TimeStamp is a date and a time with no zone, such as 2026-11-29 14:48:35.
	TimeStamp
	// TimeStampZone is a date and a time that name one instant, which a client
	// shows in the zone of its session with the offset.
	TimeStampZone
)

// String satisfies [fmt.Stringer].
func (k TimeKind) String() string {
	switch k {
	case TimeDate:
		return "date"
	case TimeOfDay:
		return "time"
	case TimeOfDayZone:
		return "time with zone"
	case TimeStamp:
		return "timestamp"
	case TimeStampZone:
		return "timestamp with zone"
	}
	return "none"
}

// TimeKinds returns a function for [Info.TimeKind] that gives the kind of a
// column from the name that the driver reports for its type. A name matches in
// any case and without its size, and a column with any other name, and a column
// with no name, has no kind. See D309.
func TimeKinds(kinds map[TimeKind][]string) func(*sql.ColumnType) TimeKind {
	byName := make(map[string]TimeKind)
	for kind, names := range kinds {
		for _, name := range names {
			byName[strings.ToUpper(name)] = kind
		}
	}
	return func(ct *sql.ColumnType) TimeKind {
		name, _, _ := strings.Cut(strings.ToUpper(ct.DatabaseTypeName()), "(")
		return byName[strings.TrimSpace(name)]
	}
}

// TimeKind returns what the column holds when it is a date or a time, from the
// type that the driver reports for it. It returns zero when the column is
// neither, when the model of d records no kinds, or when no model was built for
// d. See [Info.TimeKind].
func (d Dialect) TimeKind(ct *sql.ColumnType) TimeKind {
	info, ok := d.Info()
	if !ok || info.TimeKind == nil {
		return 0
	}
	return info.TimeKind(ct)
}
