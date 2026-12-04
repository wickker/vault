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

func TestVersionOneWritesBlockedOnlyAfterKeys(t *testing.T) {
	v1, v2 := openapi.EncVersionServer, openapi.EncVersionClient
	writes := []struct {
		name string
		call func(*VaultService, context.Context, *openapi.EncVersion) (visit, error)
	}{
		{"create category", func(s *VaultService, ctx context.Context, ver *openapi.EncVersion) (visit, error) {
			r, err := s.CreateCategory(ctx, openapi.CreateCategoryRequestObject{Body: &openapi.CreateCategoryJSONRequestBody{Name: "x", Color: "#fff", EncVersion: ver}})
			return r.VisitCreateCategoryResponse, err
		}},
		{"update category", func(s *VaultService, ctx context.Context, ver *openapi.EncVersion) (visit, error) {
			r, err := s.UpdateCategory(ctx, openapi.UpdateCategoryRequestObject{CategoryId: 1, Body: &openapi.UpdateCategoryJSONRequestBody{Name: "x", Color: "#fff", EncVersion: ver}})
			return r.VisitUpdateCategoryResponse, err
		}},
		{"create item", func(s *VaultService, ctx context.Context, ver *openapi.EncVersion) (visit, error) {
			r, err := s.CreateItem(ctx, openapi.CreateItemRequestObject{Body: &openapi.CreateItemJSONRequestBody{Name: "x", CategoryId: 1, EncVersion: ver}})
			return r.VisitCreateItemResponse, err
		}},
		{"update item", func(s *VaultService, ctx context.Context, ver *openapi.EncVersion) (visit, error) {
			r, err := s.UpdateItem(ctx, openapi.UpdateItemRequestObject{ItemId: 1, Body: &openapi.UpdateItemJSONRequestBody{Name: "x", CategoryId: 1, EncVersion: ver}})
			return r.VisitUpdateItemResponse, err
		}},
		{"create record", func(s *VaultService, ctx context.Context, ver *openapi.EncVersion) (visit, error) {
			r, err := s.CreateRecord(ctx, openapi.CreateRecordRequestObject{Body: &openapi.CreateRecordJSONRequestBody{Name: "x", Value: "x", ItemId: 1, EncVersion: ver}})
			return r.VisitCreateRecordResponse, err
		}},
		{"update record", func(s *VaultService, ctx context.Context, ver *openapi.EncVersion) (visit, error) {
			r, err := s.UpdateRecord(ctx, openapi.UpdateRecordRequestObject{RecordId: 1, Body: &openapi.UpdateRecordJSONRequestBody{Name: "x", Value: "x", EncVersion: ver}})
			return r.VisitUpdateRecordResponse, err
		}},
	}
	cases := []struct {
		name    string
		hasKeys bool
		version *openapi.EncVersion
		blocked bool
	}{
		{"keys, version 1 sent", true, &v1, true},
		{"keys, version absent", true, nil, true},
		{"keys, version 2", true, &v2, false},
		{"no keys, version 1", false, &v1, false},
		{"no keys, version absent", false, nil, false},
	}
	for _, w := range writes {
		for _, c := range cases {
			t.Run(w.name+", "+c.name, func(t *testing.T) {
				ctx := context.WithValue(context.Background(), "logger", zerolog.Nop())
				ctx = context.WithValue(ctx, "user", &clerk.User{ID: "user_a"})
				svc := NewVaultService(sqlc.New(&fakeDB{failErr: pgx.ErrNoRows, hasKeys: c.hasKeys}), nil, "0123456789abcdef")

				write, err := w.call(svc, ctx, c.version)
				if err != nil {
					t.Fatal(err)
				}
				rec := httptest.NewRecorder()
				if err := write(rec); err != nil {
					t.Fatal(err)
				}
				if got := rec.Code == http.StatusConflict; got != c.blocked {
					t.Fatalf("status = %d, blocked = %v, want %v", rec.Code, got, c.blocked)
				}
				if c.blocked {
					var body openapi.Error
					if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Message != staleClientMessage {
						t.Errorf("body = %s, want message %q", rec.Body.String(), staleClientMessage)
					}
				}
			})
		}
	}
}
