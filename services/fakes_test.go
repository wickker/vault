package services

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// visit is the Visit*Response method every generated response object has.
type visit func(http.ResponseWriter) error

// fakeDB stands in for the pgx pool. Its first okQueries QueryRow calls
// succeed and the rest fail with failErr, or a generic error when that is nil.
type fakeDB struct {
	userID    string
	okQueries int
	failErr   error
	calls     int
}

func (f *fakeDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected exec")
}

func (f *fakeDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return emptyRows{}, nil
}

func (f *fakeDB) QueryRow(_ context.Context, _ string, _ ...interface{}) pgx.Row {
	f.calls++
	if f.calls <= f.okQueries {
		return fakeRow{userID: f.userID}
	}
	if f.failErr != nil {
		return fakeRow{err: f.failErr}
	}
	return fakeRow{err: errors.New("db failed")}
}

type emptyRows struct{}

func (emptyRows) Close()                                       {}
func (emptyRows) Err() error                                   { return nil }
func (emptyRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (emptyRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (emptyRows) Next() bool                                   { return false }
func (emptyRows) Scan(...any) error                            { return nil }
func (emptyRows) Values() ([]any, error)                       { return nil, nil }
func (emptyRows) RawValues() [][]byte                          { return nil }
func (emptyRows) Conn() *pgx.Conn                              { return nil }

type fakeRow struct {
	userID string
	err    error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	for _, d := range dest {
		switch p := d.(type) {
		case *int32:
			*p = 1
		case *string:
			*p = r.userID
		}
	}
	return nil
}
