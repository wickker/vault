package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
)

type visit func(http.ResponseWriter) error

func TestNoRowsReturns404(t *testing.T) {
	name := "x"
	v2 := openapi.EncVersionClient
	tests := []struct {
		name string
		call func(*VaultService, context.Context) (visit, error)
	}{
		{"update category", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.UpdateCategory(ctx, openapi.UpdateCategoryRequestObject{CategoryId: 1, Body: &openapi.UpdateCategoryJSONRequestBody{Name: name, Color: "#fff", EncVersion: &v2}})
			return r.VisitUpdateCategoryResponse, err
		}},
		{"delete category", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.DeleteCategory(ctx, openapi.DeleteCategoryRequestObject{CategoryId: 1})
			return r.VisitDeleteCategoryResponse, err
		}},
		{"create item", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.CreateItem(ctx, openapi.CreateItemRequestObject{Body: &openapi.CreateItemJSONRequestBody{Name: name, CategoryId: 1, EncVersion: &v2}})
			return r.VisitCreateItemResponse, err
		}},
		{"update item", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.UpdateItem(ctx, openapi.UpdateItemRequestObject{ItemId: 1, Body: &openapi.UpdateItemJSONRequestBody{Name: name, CategoryId: 1, EncVersion: &v2}})
			return r.VisitUpdateItemResponse, err
		}},
		{"read records", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.GetRecordsByItem(ctx, openapi.GetRecordsByItemRequestObject{Params: openapi.GetRecordsByItemParams{ItemId: 1}})
			return r.VisitGetRecordsByItemResponse, err
		}},
		{"create record", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.CreateRecord(ctx, openapi.CreateRecordRequestObject{Body: &openapi.CreateRecordJSONRequestBody{Name: name, Value: name, ItemId: 1, EncVersion: &v2}})
			return r.VisitCreateRecordResponse, err
		}},
		{"update record", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.UpdateRecord(ctx, openapi.UpdateRecordRequestObject{RecordId: 1, Body: &openapi.UpdateRecordJSONRequestBody{Name: name, Value: name, EncVersion: &v2}})
			return r.VisitUpdateRecordResponse, err
		}},
		{"delete record", func(v *VaultService, ctx context.Context) (visit, error) {
			r, err := v.DeleteRecord(ctx, openapi.DeleteRecordRequestObject{RecordId: 1})
			return r.VisitDeleteRecordResponse, err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), "logger", zerolog.Nop())
			ctx = context.WithValue(ctx, "user", &clerk.User{ID: "user_b"})
			svc := NewVaultService(sqlc.New(&fakeDB{failErr: pgx.ErrNoRows}), nil)

			write, err := tt.call(svc, ctx)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			if err := write(rec); err != nil {
				t.Fatal(err)
			}

			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404", rec.Code)
			}
			var body openapi.Error
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Message != "not found" {
				t.Errorf("body = %s, want message \"not found\"", rec.Body.String())
			}
		})
	}
}
