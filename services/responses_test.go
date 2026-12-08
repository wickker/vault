package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
)

const requestID = "0197a2b4-7c3e-7000-8000-000000000001"

func TestServerErrorHidesTheWrappedError(t *testing.T) {
	leaks := []string{
		`ERROR: relation "records" does not exist (SQLSTATE 42P01)`,
		"invalid PKCS#7 padding",
		"no rows in result set",
		"clerk: token expired",
	}
	v2 := openapi.EncVersionClient
	for _, leak := range leaks {
		t.Run(leak, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), "logger", zerolog.Nop())
			ctx = context.WithValue(ctx, "requestId", requestID)
			ctx = context.WithValue(ctx, "user", &clerk.User{ID: "user_a"})
			svc := NewVaultService(sqlc.New(&fakeDB{failErr: errors.New(leak)}), nil)

			resp, err := svc.UpdateCategory(ctx, openapi.UpdateCategoryRequestObject{CategoryId: 1, Body: &openapi.UpdateCategoryJSONRequestBody{Name: "x", Color: "#fff", EncVersion: &v2}})
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			if err := resp.VisitUpdateCategoryResponse(rec); err != nil {
				t.Fatal(err)
			}

			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status = %d, want 500", rec.Code)
			}
			var body openapi.Error
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if want := "internal error (request ID " + requestID + ")"; body.Message != want {
				t.Errorf("message = %q, want %q", body.Message, want)
			}
			if strings.Contains(rec.Body.String(), leak) {
				t.Errorf("body leaks %q: %s", leak, rec.Body.String())
			}
		})
	}
}

func TestServerErrorWithoutRequestID(t *testing.T) {
	if got := serverError(context.Background()).Body.Message; got != "internal error" {
		t.Errorf("message = %q, want %q", got, "internal error")
	}
}

func TestMissingUserReturns401(t *testing.T) {
	ctx := context.WithValue(context.Background(), "logger", zerolog.Nop())
	svc := NewVaultService(sqlc.New(&fakeDB{}), nil)

	resp, err := svc.GetCategories(ctx, openapi.GetCategoriesRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := resp.VisitGetCategoriesResponse(rec); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnauthorized || strings.TrimSpace(rec.Body.String()) != `{"message":"unauthorized"}` {
		t.Errorf("got %d %s, want 401 unauthorized", rec.Code, rec.Body.String())
	}
}
