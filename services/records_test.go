package services

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
)

const leakValue = "leak-check"

type fakeDB struct {
	userID    string
	okQueries int
	failErr   error
	hasKeys   bool
	calls     int
}

func (f *fakeDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected exec")
}

func (f *fakeDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return emptyRows{}, nil
}

func (f *fakeDB) QueryRow(_ context.Context, sql string, _ ...interface{}) pgx.Row {
	if strings.Contains(sql, "FROM user_keys") {
		return fakeRow{hasKeys: f.hasKeys}
	}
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
	userID  string
	hasKeys bool
	err     error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	for _, d := range dest {
		switch p := d.(type) {
		case *bool:
			*p = r.hasKeys
		case *int32:
			*p = 1
		case *string:
			*p = r.userID
		}
	}
	return nil
}

func TestRecordWritesLogUserIDAndNeverTheValue(t *testing.T) {
	const userID = "user_leakcheck"
	tests := []struct {
		name      string
		key       string
		okQueries int
		call      func(*VaultService, context.Context) error
	}{
		{"create, encrypt fails", "12345", 1, createRecord},
		{"update, encrypt fails", "12345", 1, updateRecord},
		{"create, insert fails", "0123456789abcdef", 1, createRecord},
		{"update, update fails", "0123456789abcdef", 0, updateRecord},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			ctx := context.WithValue(context.Background(), "logger", zerolog.New(&out))
			ctx = context.WithValue(ctx, "user", &clerk.User{ID: userID})
			svc := NewVaultService(sqlc.New(&fakeDB{userID: userID, okQueries: tt.okQueries}), nil, tt.key)

			if err := tt.call(svc, ctx); err != nil {
				t.Fatal(err)
			}

			got := out.String()
			if !bytes.Contains(out.Bytes(), []byte(`"user_id":"`+userID+`"`)) {
				t.Errorf("log lacks user_id field: %s", got)
			}
			if bytes.Contains(out.Bytes(), []byte(leakValue)) {
				t.Errorf("log contains the record value: %s", got)
			}
		})
	}
}

func createRecord(svc *VaultService, ctx context.Context) error {
	resp, err := svc.CreateRecord(ctx, openapi.CreateRecordRequestObject{
		Body: &openapi.CreateRecordJSONRequestBody{Name: "password", Value: leakValue, ItemId: 1},
	})
	return expect500(resp, err)
}

func updateRecord(svc *VaultService, ctx context.Context) error {
	resp, err := svc.UpdateRecord(ctx, openapi.UpdateRecordRequestObject{
		RecordId: 1,
		Body:     &openapi.UpdateRecordJSONRequestBody{Name: "password", Value: leakValue},
	})
	return expect500(resp, err)
}

func expect500(resp any, err error) error {
	if err != nil {
		return err
	}
	switch resp.(type) {
	case openapi.CreateRecord5XXJSONResponse, openapi.UpdateRecord5XXJSONResponse:
		return nil
	}
	return errors.New("expected a 5XX response")
}
