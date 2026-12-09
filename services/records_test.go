package services

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
	"vault/reqctx"
)

const leakValue = "leak-check"

func TestRecordWritesLogUserIDAndNeverTheValue(t *testing.T) {
	const userID = "user_leakcheck"
	tests := []struct {
		name      string
		okQueries int
		call      func(*VaultService, context.Context) error
	}{
		{"create, insert fails", 1, createRecord},
		{"update, update fails", 0, updateRecord},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			ctx := reqctx.WithLogger(context.Background(), zerolog.New(&out))
			ctx = reqctx.WithUser(ctx, &clerk.User{ID: userID})
			svc := NewVaultService(sqlc.New(&fakeDB{userID: userID, okQueries: tt.okQueries}), nil)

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

var v2 = openapi.EncVersionClient

func createRecord(svc *VaultService, ctx context.Context) error {
	resp, err := svc.CreateRecord(ctx, openapi.CreateRecordRequestObject{
		Body: &openapi.CreateRecordJSONRequestBody{Name: "password", Value: leakValue, ItemId: 1, EncVersion: &v2},
	})
	return expect500(resp, err)
}

func updateRecord(svc *VaultService, ctx context.Context) error {
	resp, err := svc.UpdateRecord(ctx, openapi.UpdateRecordRequestObject{
		RecordId: 1,
		Body:     &openapi.UpdateRecordJSONRequestBody{Name: "password", Value: leakValue, EncVersion: &v2},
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
