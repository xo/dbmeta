package test

import (
	"context"
	"os"
	"testing"

	"github.com/xo/dbmeta"
)

// timeColumn is a column of a probe and the kind that the model finds in it.
// The zero kind is a column that is not a date or a time.
type timeColumn struct {
	name string
	kind dbmeta.TimeKind
}

// timeProbe is a statement that returns one column of each date and time type of
// the product, and a few that are not, in this order.
type timeProbe struct {
	setup   []string
	query   string
	cleanup []string
	cols    []timeColumn
}

var timeProbes = map[dbmeta.Dialect]timeProbe{
	dbmeta.PostgreSQL: {
		query: "SELECT now()::date, now()::time, now()::timetz, now()::timestamp, now()::timestamptz, 'a'::text, 1::int, '1 day'::interval",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"time", dbmeta.TimeOfDay}, {"timetz", dbmeta.TimeOfDayZone},
			{"timestamp", dbmeta.TimeStamp}, {"timestamptz", dbmeta.TimeStampZone}, {"text", 0}, {"int", 0}, {"interval", 0}},
	},
	dbmeta.CockroachDB: {
		query: "SELECT now()::date, now()::time, now()::timetz, now()::timestamp, now()::timestamptz, 'a'::text, 1::int, '1 day'::interval",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"time", dbmeta.TimeOfDay}, {"timetz", dbmeta.TimeOfDayZone},
			{"timestamp", dbmeta.TimeStamp}, {"timestamptz", dbmeta.TimeStampZone}, {"text", 0}, {"int", 0}, {"interval", 0}},
	},
	dbmeta.CrateDB: {
		query: "SELECT current_date, now()::timestamp, now()::timestamptz, 'a'::text, 1::int",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"timestamp", dbmeta.TimeStamp},
			{"timestamptz", dbmeta.TimeStampZone}, {"text", 0}, {"int", 0}},
	},
	dbmeta.MySQL: {
		setup: []string{
			"CREATE TEMPORARY TABLE dbm_time (d date, t time, dt datetime, ts timestamp, y year, c char(3), i int)",
			"INSERT INTO dbm_time VALUES ('2020-01-01', '01:00:00', '2020-01-01 01:00:00', '2020-01-01 01:00:00', 2020, 'abc', 1)",
		},
		query: "SELECT d, t, dt, ts, y, c, i FROM dbm_time",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"time", dbmeta.TimeOfDay}, {"datetime", dbmeta.TimeStamp},
			{"timestamp", dbmeta.TimeStamp}, {"year", 0}, {"char", 0}, {"int", 0}},
	},
	dbmeta.SQLServer: {
		query: "SELECT CAST('2020-01-01' AS date), CAST('01:00:00' AS time), CAST('2020-01-01' AS datetime), CAST('2020-01-01' AS datetime2), " +
			"CAST('2020-01-01 00:00:00 +00:00' AS datetimeoffset), CAST('2020-01-01' AS smalldatetime), 'a', 1",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"time", dbmeta.TimeOfDay}, {"datetime", dbmeta.TimeStamp},
			{"datetime2", dbmeta.TimeStamp}, {"datetimeoffset", dbmeta.TimeStampZone}, {"smalldatetime", dbmeta.TimeStamp},
			{"varchar", 0}, {"int", 0}},
	},
	dbmeta.Oracle: {
		query: "SELECT DATE '2020-01-01', TIMESTAMP '2020-01-01 01:00:00', TIMESTAMP '2020-01-01 01:00:00 +00:00', " +
			"CAST(TIMESTAMP '2020-01-01 01:00:00' AS TIMESTAMP WITH LOCAL TIME ZONE), 'a', 1 FROM dual",
		cols: []timeColumn{{"date", dbmeta.TimeStamp}, {"timestamp", dbmeta.TimeStamp}, {"timestamp with time zone", dbmeta.TimeStampZone},
			{"timestamp with local time zone", dbmeta.TimeStampZone}, {"char", 0}, {"number", 0}},
	},
	dbmeta.SQLite3: {
		setup: []string{
			"CREATE TEMPORARY TABLE dbm_time (d date, dt datetime, ts timestamp, t time, x text, i integer)",
			"INSERT INTO dbm_time VALUES ('2020-01-01', '2020-01-01 01:00:00', '2020-01-01 01:00:00', '01:00:00', 'abc', 1)",
		},
		query: "SELECT d, dt, ts, t, x, i FROM dbm_time",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"datetime", dbmeta.TimeStamp}, {"timestamp", dbmeta.TimeStamp},
			{"time", dbmeta.TimeOfDay}, {"text", 0}, {"integer", 0}},
	},
	dbmeta.DuckDB: {
		query: "SELECT DATE '2020-01-01', TIME '01:00:00', TIMETZ '01:00:00+00', TIMESTAMP '2020-01-01 01:00:00', " +
			"TIMESTAMPTZ '2020-01-01 01:00:00+00', INTERVAL 1 DAY, 'a', 1",
		cols: []timeColumn{{"date", dbmeta.TimeDate}, {"time", dbmeta.TimeOfDay}, {"timetz", dbmeta.TimeOfDayZone},
			{"timestamp", dbmeta.TimeStamp}, {"timestamptz", dbmeta.TimeStampZone}, {"interval", 0}, {"varchar", 0}, {"integer", 0}},
	},
}

// TestTimeKindIsMeasured reads a row that holds each date and time type of the
// product through each driver that dburl names, and holds the model to the kind
// of each (D309).
func TestTimeKindIsMeasured(t *testing.T) {
	for _, tg := range alignTargets {
		probe, ok := timeProbes[tg.dialect]
		if !ok {
			continue
		}
		for _, driver := range tg.drivers {
			t.Run(string(tg.dialect)+"/"+driver, func(t *testing.T) {
				dsn, ok := tg.dsns[driver]
				if !ok {
					if dsn = os.Getenv(tg.env); dsn == "" {
						t.Skipf("set %s to run against a server", tg.env)
					}
				}
				measureTimeKind(t, tg, probe, driver, dsn)
			})
		}
	}
}

func measureTimeKind(t *testing.T, tg alignTarget, probe timeProbe, driver, dsn string) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	db := openAt(t, driver, dsn)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	defer conn.Close()
	for _, q := range tg.before {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("preparing the session: %v", err)
		}
	}
	for _, q := range tg.after {
		defer conn.ExecContext(ctx, q) //nolint:errcheck // a cleanup at the end is best effort
	}
	for _, q := range probe.cleanup {
		defer conn.ExecContext(ctx, q) //nolint:errcheck // a cleanup at the end is best effort
	}
	for _, q := range probe.setup {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("making the probe table: %v\n%s", err, q)
		}
	}
	rows, err := conn.QueryContext(ctx, probe.query)
	if err != nil {
		t.Fatalf("reading the probe: %v", err)
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		t.Fatalf("reading the column types: %v", err)
	}
	if len(types) != len(probe.cols) {
		t.Fatalf("the probe returns %d columns, and the test names %d", len(types), len(probe.cols))
	}
	for i, c := range probe.cols {
		got := tg.dialect.TimeKind(types[i])
		t.Logf("%-32s reports %-26q scans %-18v kind %v", c.name, types[i].DatabaseTypeName(), types[i].ScanType(), got)
		if got != c.kind {
			t.Errorf("%s: the driver reports %q, and the model finds %q, where %q is expected", c.name, types[i].DatabaseTypeName(), got, c.kind)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading the rows: %v", err)
	}
}
