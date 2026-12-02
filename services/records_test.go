package services

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
)

const leakValue = "leak-check"

// fakeDB answers the first okQueries QueryRow calls with a row owned by userID
// and fails every later one.
type fakeDB struct {
	userID    string
	okQueries int
	calls     int
}

func (f *fakeDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected exec")
}

func (f *fakeDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (f *fakeDB) QueryRow(context.Context, string, ...interface{}) pgx.Row {
	f.calls++
	return fakeRow{userID: f.userID, ok: f.calls <= f.okQueries}
}

type fakeRow struct {
	userID string
	ok     bool
}

func (r fakeRow) Scan(dest ...any) error {
	if !r.ok {
		return errors.New("db failed")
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
		{"update, update fails", "0123456789abcdef", 1, updateRecord},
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
