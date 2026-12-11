// Package testdb provides a pgx-compatible database handle that answers queries
// from canned results, so HTTP handlers can be tested without Postgres.
//
// Each canned answer is matched against a substring of the statement sqlc
// generated. That keeps tests independent of sqlc's argument ordering, at the
// cost of coupling them to the SQL text in api/sql/query.sql.
package testdb

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/database"
)

// Handler is one canned answer. Match is a substring of the SQL statement; Rows
// answers a :many query, Row answers a :one query, Err fails either.
type Handler struct {
	Match string
	Rows  [][]any
	Row   []any
	Err   error
}

// DB is a database.DBTX implementation backed by Handler values.
type DB struct {
	mu       sync.Mutex
	handlers []Handler
	calls    int
}

var _ database.DBTX = (*DB)(nil)

// New builds a DB. Unmatched statements answer with no rows and no error, which
// is what an empty table looks like to most queries here.
func New(handlers ...Handler) *DB {
	return &DB{handlers: handlers}
}

// Calls reports how many statements have been executed, so a test can prove a
// cached response skipped the database.
func (d *DB) Calls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls
}

// Exec records the call and succeeds with an empty command tag.
func (d *DB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	d.calls++
	h, err := d.lookup(sql)
	d.mu.Unlock()
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	if h != nil && h.Err != nil {
		return pgconn.CommandTag{}, h.Err
	}
	return pgconn.CommandTag{}, nil
}

// Query returns the canned rows for the statement, or no rows when unmatched.
func (d *DB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	d.calls++
	h, err := d.lookup(sql)
	d.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if h == nil {
		return newRows(nil), nil
	}
	return newRows(h.Rows), h.Err
}

// QueryRow returns the canned row for the statement. An unmatched statement
// scans into zero values, i.e. an empty result rather than an error.
func (d *DB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	d.mu.Lock()
	d.calls++
	h, err := d.lookup(sql)
	d.mu.Unlock()
	if err != nil {
		return errorRow{err}
	}
	if h == nil {
		return errorRow{nil}
	}
	if h.Err != nil {
		return errorRow{h.Err}
	}
	return valueRow{h.Row}
}

// lookup finds the first handler whose Match is contained in sql.
func (d *DB) lookup(sql string) (*Handler, error) {
	for i := range d.handlers {
		if strings.Contains(sql, d.handlers[i].Match) {
			return &d.handlers[i], nil
		}
	}
	return nil, nil
}

// valueRow is a single-row result; a nil slice leaves every destination at its
// zero value, which is how this fake represents NULL.
type valueRow struct {
	values []any
}

func (r valueRow) Scan(dest ...any) error {
	if len(r.values) == 0 {
		return nil
	}
	if len(dest) != len(r.values) {
		return fmt.Errorf("testdb: %d destinations for %d columns", len(dest), len(r.values))
	}
	for i := range dest {
		if err := assign(dest[i], r.values[i]); err != nil {
			return err
		}
	}
	return nil
}

// errorRow is a result the caller should treat as the given error.
type errorRow struct {
	err error
}

func (r errorRow) Scan(...any) error { return r.err }

type rows struct {
	data   [][]any
	index  int
	closed bool
}

func newRows(data [][]any) *rows { return &rows{data: data, index: -1} }

func (r *rows) Close()                                       { r.closed = true }
func (r *rows) Err() error                                   { return nil }
func (r *rows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *rows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *rows) RawValues() [][]byte                          { return nil }
func (r *rows) Conn() *pgx.Conn                              { return nil }
func (r *rows) TypeMap() *pgtype.Map                         { return nil }

func (r *rows) Next() bool {
	if r.closed || r.index+1 >= len(r.data) {
		return false
	}
	r.index++
	return true
}

func (r *rows) Scan(dest ...any) error {
	if r.index < 0 || r.index >= len(r.data) {
		return fmt.Errorf("testdb: Scan without Next")
	}
	current := r.data[r.index]
	if len(dest) != len(current) {
		return fmt.Errorf("testdb: %d destinations for %d columns", len(dest), len(current))
	}
	for i := range dest {
		if err := assign(dest[i], current[i]); err != nil {
			return err
		}
	}
	return nil
}

func (r *rows) Values() ([]any, error) {
	if r.index < 0 || r.index >= len(r.data) {
		return nil, fmt.Errorf("testdb: Values without Next")
	}
	return r.data[r.index], nil
}

// assign copies a canned value into a scan destination. A nil value means NULL:
// the destination keeps its zero value, which for pgtype.* is "invalid".
func assign(dest any, value any) error {
	if value == nil {
		return nil
	}
	dv := reflect.ValueOf(dest)
	if dv.Kind() != reflect.Pointer || dv.IsNil() {
		return fmt.Errorf("testdb: scan destination must be a non-nil pointer, got %T", dest)
	}
	sv := reflect.ValueOf(value)
	target := dv.Elem()
	if !sv.Type().AssignableTo(target.Type()) {
		return fmt.Errorf("testdb: cannot scan %T into %s", value, target.Type())
	}
	target.Set(sv)
	return nil
}
