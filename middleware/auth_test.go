package middleware

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/gin-gonic/gin"

	"vault/reqctx"
)

func TestOriginSetAllows(t *testing.T) {
	tests := []struct {
		name    string
		origins string
		azp     string
		want    bool
	}{
		{"exact match", "http://localhost:5173", "http://localhost:5173", true},
		{"empty azp", "http://localhost:5173", "", false},
		{"prefix of an origin", "http://localhost:5173", "http://localhost", false},
		{"origin is a prefix of azp", "http://localhost:5173", "http://localhost:5173.evil.example", false},
		{"different case", "http://localhost:5173", "HTTP://LOCALHOST:5173", false},
		{"spaces around commas", " http://localhost:5173 , https://vault.example ", "https://vault.example", true},
		{"first of two origins", "http://localhost:5173,https://vault.example", "http://localhost:5173", true},
		{"second of two origins", "http://localhost:5173,https://vault.example", "https://vault.example", true},
		{"two origins joined", "http://localhost:5173,https://vault.example", "http://localhost:5173,https://vault.example", false},
		{"empty azp with trailing comma", "http://localhost:5173,", "", false},
		{"no origins configured", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseOrigins(tt.origins).allows(tt.azp); got != tt.want {
				t.Errorf("parseOrigins(%q).allows(%q) = %v, want %v", tt.origins, tt.azp, got, tt.want)
			}
		})
	}
}

func TestAuthRejectionHidesClerkError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(Auth("http://localhost:5173"))
	router.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"message":"unauthorized"}` {
		t.Errorf("body = %s, want the generic unauthorized message", got)
	}
}

// fakeClerk serves a key set and counts how often the server fetched it.
type fakeClerk struct {
	mu      sync.Mutex
	keys    []*clerk.JSONWebKey
	err     error
	hold    chan struct{}
	fetches int
}

func (f *fakeClerk) fetch(context.Context) (*clerk.JSONWebKeySet, error) {
	f.mu.Lock()
	f.fetches++
	keys, err, hold := slices.Clone(f.keys), f.err, f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if err != nil {
		return nil, err
	}
	return &clerk.JSONWebKeySet{Keys: keys}, nil
}

// holdFetches makes each fetch wait until release is closed, like a hanging Clerk.
func (f *fakeClerk) holdFetches(release chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hold = release
}

func (f *fakeClerk) serve(keys ...*clerk.JSONWebKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys, f.err = keys, nil
}

func (f *fakeClerk) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeClerk) fetchCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetches
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// signingKey stands in for one of Clerk's RS256 signing keys.
type signingKey struct {
	kid  string
	priv *rsa.PrivateKey
}

func newSigningKey(t *testing.T, kid string) signingKey {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return signingKey{kid: kid, priv: priv}
}

func (k signingKey) public() *clerk.JSONWebKey {
	return &clerk.JSONWebKey{Key: &k.priv.PublicKey, KeyID: k.kid, Algorithm: "RS256"}
}

// token signs a session JWT shaped like Clerk's, with the given kid header.
func (k signingKey) token(t *testing.T, kid, sub, azp string, exp time.Time) string {
	t.Helper()
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(b)
	}
	now := time.Now()
	signed := enc(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid}) + "." + enc(map[string]any{
		"iss": "https://clerk.vault.test",
		"sub": sub,
		"azp": azp,
		"sid": "sess_test",
		"iat": now.Add(-10 * time.Second).Unix(),
		"nbf": now.Add(-10 * time.Second).Unix(),
		"exp": exp.Unix(),
	})
	digest := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, k.priv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (k signingKey) good(t *testing.T, sub string) string {
	return k.token(t, k.kid, sub, origin, time.Now().Add(time.Minute))
}

const origin = "http://localhost:5173"

type authHarness struct {
	clerk  *fakeClerk
	clock  *fakeClock
	router *gin.Engine
}

// newAuthHarness serves one route behind the auth middleware. The route
// answers with the user ID that auth stored.
func newAuthHarness(t *testing.T, keys ...*clerk.JSONWebKey) *authHarness {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := &authHarness{clerk: &fakeClerk{keys: keys}, clock: &fakeClock{t: time.Unix(1_800_000_000, 0)}}
	h.router = gin.New()
	h.router.Use(authWithKeys(origin, &keyCache{fetch: h.clerk.fetch, now: h.clock.now}))
	h.router.GET("/", func(c *gin.Context) {
		id, ok := reqctx.UserID(c.Request.Context())
		if !ok {
			c.String(http.StatusInternalServerError, "no user ID")
			return
		}
		c.String(http.StatusOK, id)
	})
	return h
}

func (h *authHarness) call(token string) (int, string) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (h *authHarness) expect(t *testing.T, token string, wantCode int, wantBody string, wantFetches int) {
	t.Helper()
	code, body := h.call(token)
	if code != wantCode || body != wantBody {
		t.Errorf("got %d %s, want %d %s", code, body, wantCode, wantBody)
	}
	if got := h.clerk.fetchCount(); got != wantFetches {
		t.Errorf("Clerk key fetches = %d, want %d", got, wantFetches)
	}
}

const unauthorized = `{"message":"unauthorized"}`

func TestAuthUsesTheCachedKeyWithoutCallingClerk(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())

	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)
	h.expect(t, k1.good(t, "user_b"), 200, "user_b", 1)
}

func TestAuthConcurrentFirstRequestsShareOneFetch(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())
	token := k1.good(t, "user_a")

	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = h.call(token)
		}()
	}
	wg.Wait()

	for i, code := range codes {
		if code != 200 {
			t.Errorf("request %d got %d, want 200", i, code)
		}
	}
	if got := h.clerk.fetchCount(); got != 1 {
		t.Errorf("Clerk key fetches = %d, want 1", got)
	}
}

func TestAuthUnknownKidRefetchesOncePerWindow(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	h.clock.advance(keyRefetchInterval)
	h.expect(t, k1.token(t, "kid_unknown", "user_a", origin, time.Now().Add(time.Minute)), 401, unauthorized, 2)

	h.clock.advance(keyRefetchInterval - time.Second)
	h.expect(t, k1.token(t, "kid_other", "user_a", origin, time.Now().Add(time.Minute)), 401, unauthorized, 2)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 2)
}

func TestAuthAcceptsARotatedKeyAfterTheWindow(t *testing.T) {
	k1, k2 := newSigningKey(t, "kid_1"), newSigningKey(t, "kid_2")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	h.clerk.serve(k1.public(), k2.public())
	h.clock.advance(time.Second)
	h.expect(t, k2.good(t, "user_a"), 401, unauthorized, 1)

	h.clock.advance(keyRefetchInterval)
	h.expect(t, k2.good(t, "user_a"), 200, "user_a", 2)
	h.expect(t, k1.good(t, "user_b"), 200, "user_b", 2)
}

func TestAuthFailedKeyFetchIsUnauthorized(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())
	h.clerk.fail(errors.New("clerk: 503 service unavailable"))

	h.expect(t, k1.good(t, "user_a"), 401, unauthorized, 1)
	h.expect(t, k1.good(t, "user_a"), 401, unauthorized, 1)

	h.clerk.serve(k1.public())
	h.clock.advance(keyRefetchInterval)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 2)
}

func TestAuthRejectsTokensTheCachedKeyDoesNotAccept(t *testing.T) {
	k1, forger := newSigningKey(t, "kid_1"), newSigningKey(t, "kid_forger")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	tests := []struct {
		name  string
		token string
	}{
		{"signed by another key under a cached kid", forger.token(t, "kid_1", "user_a", origin, time.Now().Add(time.Minute))},
		{"expired a second ago", k1.token(t, "kid_1", "user_a", origin, time.Now().Add(-time.Second))},
		{"azp from another origin", k1.token(t, "kid_1", "user_a", "https://evil.example", time.Now().Add(time.Minute))},
		{"no azp", k1.token(t, "kid_1", "user_a", "", time.Now().Add(time.Minute))},
		{"no subject", k1.token(t, "kid_1", "", origin, time.Now().Add(time.Minute))},
		{"no kid", k1.token(t, "", "user_a", origin, time.Now().Add(time.Minute))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := h.call(tt.token)
			if code != 401 || body != unauthorized {
				t.Errorf("got %d %s, want 401 %s", code, body, unauthorized)
			}
		})
	}
	if got := h.clerk.fetchCount(); got != 1 {
		t.Errorf("Clerk key fetches = %d, want 1", got)
	}
}

// A key Clerk removes stops working within the hour, even if no token with a new kid ever arrives.
func TestAuthDropsARemovedKeyAfterMaxAge(t *testing.T) {
	k1, k2 := newSigningKey(t, "kid_1"), newSigningKey(t, "kid_2")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	h.clerk.serve(k2.public())
	h.clock.advance(59 * time.Minute)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	h.clock.advance(time.Minute)
	h.expect(t, k1.good(t, "user_a"), 401, unauthorized, 2)
	h.expect(t, k2.good(t, "user_a"), 200, "user_a", 2)
}

// When the set is stale and Clerk is down, the cached keys keep working, and
// Clerk is still asked at most once per keyRefetchInterval.
func TestAuthStaleKeysServeWhileClerkIsDown(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	h.clerk.fail(errors.New("clerk: 503 service unavailable"))
	h.clock.advance(time.Hour)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 2)
	h.clock.advance(time.Second)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 2)

	h.clerk.serve(k1.public())
	h.clock.advance(keyRefetchInterval)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 3)
	h.clock.advance(time.Second)
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 3)
}

// While an hourly refresh hangs, requests with a cached kid don't wait for it.
func TestAuthStaleKeyDoesNotWaitForAHangingRefresh(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)

	release := make(chan struct{})
	h.clerk.holdFetches(release)
	h.clock.advance(time.Hour)
	first, second := k1.good(t, "user_a"), k1.good(t, "user_b")

	refreshing := make(chan int, 1)
	go func() {
		code, _ := h.call(first)
		refreshing <- code
	}()
	for h.clerk.fetchCount() < 2 {
		time.Sleep(time.Millisecond)
	}

	done := make(chan int, 1)
	go func() {
		code, _ := h.call(second)
		done <- code
	}()
	select {
	case code := <-done:
		if code != 200 {
			t.Errorf("cached kid during a refresh: got %d, want 200", code)
		}
	case <-time.After(2 * time.Second):
		t.Error("a request with a cached kid waited for the hanging refresh")
	}

	close(release)
	if code := <-refreshing; code != 200 {
		t.Errorf("the request that refreshed: got %d, want 200", code)
	}
}

func TestLoggedKidIsCapped(t *testing.T) {
	long := strings.Repeat("k", 70_000)
	if got := loggedKid(long); len(got) != maxLoggedKidLen+len("...") {
		t.Errorf("len(loggedKid(70000 chars)) = %d, want %d", len(got), maxLoggedKidLen+3)
	}
	if got := loggedKid("kid_1"); got != "kid_1" {
		t.Errorf("loggedKid(%q) = %q, want it unchanged", "kid_1", got)
	}
}

// Requests with unknown kids that queued behind a slow fetch don't each start
// another fetch once it ends: the 5 s window runs from when the fetch finished.
func TestAuthQueuedUnknownKidsShareOneSlowFetch(t *testing.T) {
	k1 := newSigningKey(t, "kid_1")
	h := newAuthHarness(t, k1.public())
	h.expect(t, k1.good(t, "user_a"), 200, "user_a", 1)
	h.clock.advance(keyRefetchInterval)

	release := make(chan struct{})
	h.clerk.holdFetches(release)
	tokens := make([]string, 5)
	for i := range tokens {
		tokens[i] = newSigningKey(t, fmt.Sprintf("unknown_%d", i)).good(t, "user_a")
	}
	codes := make(chan int, len(tokens))
	for _, tok := range tokens {
		go func() {
			code, _ := h.call(tok)
			codes <- code
		}()
	}
	for h.clerk.fetchCount() < 2 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // let the others queue on the fetch

	h.clock.advance(keyRefetchInterval) // the fetch took as long as the window
	close(release)
	for range tokens {
		if code := <-codes; code != 401 {
			t.Errorf("unknown kid: got %d, want 401", code)
		}
	}
	if got := h.clerk.fetchCount(); got != 2 {
		t.Errorf("Clerk key fetches = %d, want 2", got)
	}
}
