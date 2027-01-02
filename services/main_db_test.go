package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
	"vault/reqctx"
)

var (
	adminURL     string
	adminPool    *pgxpool.Pool
	templateName string
)

func TestMain(m *testing.M) { os.Exit(runWithDatabase(m)) }

func runWithDatabase(m *testing.M) int {
	adminURL = os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		return m.Run()
	}
	ctx := context.Background()
	if _, err := url.Parse(adminURL); err != nil {
		return fail("TEST_DATABASE_URL is not a URL: %v", err)
	}
	// Check the hosts pgx will dial, fallbacks included, not the URL's own host,
	// because pgx also reads a host query parameter.
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		return fail("TEST_DATABASE_URL: %v", err)
	}
	hosts := []string{cfg.ConnConfig.Host}
	for _, f := range cfg.ConnConfig.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	for _, h := range hosts {
		if h != "localhost" && h != "127.0.0.1" && h != "::1" {
			return fail("TEST_DATABASE_URL points at %q. The database tests only run against a local server.", h)
		}
	}
	adminPool, err = pgxpool.New(ctx, adminURL)
	if err != nil {
		return fail("connect: %v", err)
	}
	defer adminPool.Close()

	templateName = "vault_tpl_" + randomHex(6)
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+templateName); err != nil {
		return fail("create template database: %v", err)
	}
	defer func() {
		_, _ = adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+templateName+" WITH (FORCE)")
	}()
	if err := applySchemas(ctx, urlFor(templateName)); err != nil {
		return fail("apply schemas: %v", err)
	}
	return m.Run()
}

func fail(format string, args ...any) int {
	fmt.Fprintf(os.Stderr, "services tests: "+format+"\n", args...)
	return 1
}

func applySchemas(ctx context.Context, dbURL string) error {
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	files, err := filepath.Glob("../db/schemas/v*.sql")
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no schema files found: %v", err)
	}
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		// No arguments, so pgx uses the simple protocol and runs the whole file.
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
	}
	return nil
}

func urlFor(database string) string {
	u, _ := url.Parse(adminURL)
	u.Path = "/" + database
	return u.String()
}

func randomHex(n int) string { return hex.EncodeToString(randomBytes(n)) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

type env struct {
	svc  *VaultService
	pool *pgxpool.Pool
	logs bytes.Buffer
}

const (
	userA = "user_a"
	userB = "user_b"
)

var (
	v1 = openapi.EncVersionServer
	v2 = openapi.EncVersionClient
)

func newEnv(t *testing.T) *env {
	t.Helper()
	if templateName == "" {
		t.Skip("TEST_DATABASE_URL is not set. Run `make test-db` to run the database tests.")
	}
	ctx := context.Background()
	name := "vault_t_" + randomHex(6)
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+templateName); err != nil {
		t.Fatalf("create database: %v", err)
	}
	pool, err := pgxpool.New(ctx, urlFor(name))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return &env{svc: NewVaultService(sqlc.New(pool), pool), pool: pool}
}

func (e *env) ctx(user string) context.Context {
	ctx := reqctx.WithLogger(context.Background(), zerolog.New(&e.logs))
	return reqctx.WithUserID(ctx, user)
}

type result struct {
	code int
	body []byte
}

func render(t *testing.T, write visit, err error) result {
	t.Helper()
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	rec := httptest.NewRecorder()
	if err := write(rec); err != nil {
		t.Fatal(err)
	}
	return result{code: rec.Code, body: rec.Body.Bytes()}
}

func (r result) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("body is not the expected JSON: %s", r.body)
	}
}

func (r result) message(t *testing.T) string {
	t.Helper()
	var body openapi.Error
	r.decode(t, &body)
	return body.Message
}

func (r result) expect(t *testing.T, code int, message string) {
	t.Helper()
	if r.code != code {
		t.Fatalf("status = %d, want %d. body: %s", r.code, code, r.body)
	}
	if message != "" {
		if got := r.message(t); got != message {
			t.Fatalf("message = %q, want %q", got, message)
		}
	}
}

func (e *env) queryOne(t *testing.T, sql string, args ...any) (v any) {
	t.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *env) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	switch n := e.queryOne(t, sql, args...).(type) {
	case int16:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	default:
		t.Fatalf("%s: %T is not an integer", sql, n)
		return 0
	}
}

func (e *env) text(t *testing.T, sql string, args ...any) string {
	t.Helper()
	return e.queryOne(t, sql, args...).(string)
}

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) softDeleted(t *testing.T, table string, id int32) bool {
	t.Helper()
	return e.queryOne(t, "SELECT deleted_at IS NOT NULL FROM "+table+" WHERE id = $1", id).(bool)
}

func (e *env) getCategories(t *testing.T, user string) result {
	t.Helper()
	r, err := e.svc.GetCategories(e.ctx(user), openapi.GetCategoriesRequestObject{})
	return render(t, r.VisitGetCategoriesResponse, err)
}

func (e *env) createCategory(t *testing.T, user, name string, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.CreateCategory(e.ctx(user), openapi.CreateCategoryRequestObject{Body: &openapi.CreateCategoryJSONRequestBody{Name: name, Color: "#fff", EncVersion: v}})
	return render(t, r.VisitCreateCategoryResponse, err)
}

func (e *env) updateCategory(t *testing.T, user string, id int32, name string, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.UpdateCategory(e.ctx(user), openapi.UpdateCategoryRequestObject{CategoryId: id, Body: &openapi.UpdateCategoryJSONRequestBody{Name: name, Color: "#000", EncVersion: v}})
	return render(t, r.VisitUpdateCategoryResponse, err)
}

func (e *env) deleteCategory(t *testing.T, user string, id int32) result {
	t.Helper()
	r, err := e.svc.DeleteCategory(e.ctx(user), openapi.DeleteCategoryRequestObject{CategoryId: id})
	return render(t, r.VisitDeleteCategoryResponse, err)
}

func (e *env) getItems(t *testing.T, user string, params openapi.GetItemsParams) result {
	t.Helper()
	if params.OrderBy == "" {
		params.OrderBy = openapi.NameAsc
	}
	r, err := e.svc.GetItems(e.ctx(user), openapi.GetItemsRequestObject{Params: params})
	return render(t, r.VisitGetItemsResponse, err)
}

func (e *env) createItem(t *testing.T, user, name string, categoryID int32, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.CreateItem(e.ctx(user), openapi.CreateItemRequestObject{Body: &openapi.CreateItemJSONRequestBody{Name: name, CategoryId: categoryID, EncVersion: v}})
	return render(t, r.VisitCreateItemResponse, err)
}

func (e *env) updateItem(t *testing.T, user string, id int32, name string, categoryID int32, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.UpdateItem(e.ctx(user), openapi.UpdateItemRequestObject{ItemId: id, Body: &openapi.UpdateItemJSONRequestBody{Name: name, CategoryId: categoryID, EncVersion: v}})
	return render(t, r.VisitUpdateItemResponse, err)
}

func (e *env) deleteItem(t *testing.T, user string, id int32) result {
	t.Helper()
	r, err := e.svc.DeleteItem(e.ctx(user), openapi.DeleteItemRequestObject{ItemId: id})
	return render(t, r.VisitDeleteItemResponse, err)
}

func (e *env) getRecords(t *testing.T, user string, itemID int32) result {
	t.Helper()
	r, err := e.svc.GetRecordsByItem(e.ctx(user), openapi.GetRecordsByItemRequestObject{Params: openapi.GetRecordsByItemParams{ItemId: itemID}})
	return render(t, r.VisitGetRecordsByItemResponse, err)
}

func (e *env) createRecord(t *testing.T, user string, itemID int32, name, value string, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.CreateRecord(e.ctx(user), openapi.CreateRecordRequestObject{Body: &openapi.CreateRecordJSONRequestBody{Name: name, Value: value, ItemId: itemID, EncVersion: v}})
	return render(t, r.VisitCreateRecordResponse, err)
}

func (e *env) updateRecord(t *testing.T, user string, id int32, name, value string, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.UpdateRecord(e.ctx(user), openapi.UpdateRecordRequestObject{RecordId: id, Body: &openapi.UpdateRecordJSONRequestBody{Name: name, Value: value, EncVersion: v}})
	return render(t, r.VisitUpdateRecordResponse, err)
}

func (e *env) deleteRecord(t *testing.T, user string, id int32) result {
	t.Helper()
	r, err := e.svc.DeleteRecord(e.ctx(user), openapi.DeleteRecordRequestObject{RecordId: id})
	return render(t, r.VisitDeleteRecordResponse, err)
}

func (e *env) getRecordTypes(t *testing.T, user string) result {
	t.Helper()
	r, err := e.svc.GetRecordTypes(e.ctx(user), openapi.GetRecordTypesRequestObject{})
	return render(t, r.VisitGetRecordTypesResponse, err)
}

func (e *env) createRecordType(t *testing.T, user, name string, hidden bool, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.CreateRecordType(e.ctx(user), openapi.CreateRecordTypeRequestObject{Body: &openapi.CreateRecordTypeJSONRequestBody{Name: name, IsHidden: hidden, EncVersion: v}})
	return render(t, r.VisitCreateRecordTypeResponse, err)
}

func (e *env) updateRecordType(t *testing.T, user string, id int32, name string, hidden bool, v *openapi.EncVersion) result {
	t.Helper()
	r, err := e.svc.UpdateRecordType(e.ctx(user), openapi.UpdateRecordTypeRequestObject{RecordTypeId: id, Body: &openapi.UpdateRecordTypeJSONRequestBody{Name: name, IsHidden: hidden, EncVersion: v}})
	return render(t, r.VisitUpdateRecordTypeResponse, err)
}

func (e *env) deleteRecordType(t *testing.T, user string, id int32) result {
	t.Helper()
	r, err := e.svc.DeleteRecordType(e.ctx(user), openapi.DeleteRecordTypeRequestObject{RecordTypeId: id})
	return render(t, r.VisitDeleteRecordTypeResponse, err)
}

type created struct{ Id int32 }

func (e *env) mustRecordType(t *testing.T, user, name string) int32 {
	t.Helper()
	res := e.createRecordType(t, user, name, true, &v2)
	res.expect(t, 201, "")
	var c created
	res.decode(t, &c)
	return c.Id
}

func (e *env) mustCategory(t *testing.T, user, name string) int32 {
	t.Helper()
	res := e.createCategory(t, user, name, &v2)
	res.expect(t, 201, "")
	var c created
	res.decode(t, &c)
	return c.Id
}

func (e *env) mustItem(t *testing.T, user, name string, categoryID int32) int32 {
	t.Helper()
	res := e.createItem(t, user, name, categoryID, &v2)
	res.expect(t, 201, "")
	var c created
	res.decode(t, &c)
	return c.Id
}

func (e *env) mustRecord(t *testing.T, user string, itemID int32, name, value string) int32 {
	t.Helper()
	res := e.createRecord(t, user, itemID, name, value, &v2)
	res.expect(t, 201, "")
	var c created
	res.decode(t, &c)
	return c.Id
}
