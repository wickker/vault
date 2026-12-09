package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"reflect"
	"strings"
	"testing"

	"vault/openapi"
)

func newBundle(verifier []byte) openapi.CreateKeysRequest {
	req := openapi.CreateKeysRequest{
		Version:            1,
		KdfParams:          openapi.KdfParams{Algorithm: "argon2id", MemoryKib: 19456, Iterations: 2, Parallelism: 1},
		KdfSalt:            randomBytes(16),
		WrappedKeyPassword: randomBytes(60),
		WrappedKeyRecovery: randomBytes(60),
	}
	if verifier != nil {
		req.Verifier = &verifier
	}
	return req
}

func newPasswordUpdate(verifier []byte) openapi.UpdatePasswordKeyJSONRequestBody {
	req := openapi.UpdatePasswordKeyJSONRequestBody{
		KdfParams:          openapi.KdfParams{Algorithm: "argon2id", MemoryKib: 8192, Iterations: 3, Parallelism: 2},
		KdfSalt:            randomBytes(16),
		WrappedKeyPassword: randomBytes(60),
	}
	if verifier != nil {
		req.Verifier = &verifier
	}
	return req
}

func (e *env) getKeys(t *testing.T, user string) result {
	t.Helper()
	r, err := e.svc.GetKeys(e.ctx(user), openapi.GetKeysRequestObject{})
	return render(t, r.VisitGetKeysResponse, err)
}

func (e *env) createKeys(t *testing.T, user string, body openapi.CreateKeysRequest) result {
	t.Helper()
	r, err := e.svc.CreateKeys(e.ctx(user), openapi.CreateKeysRequestObject{Body: &body})
	return render(t, r.VisitCreateKeysResponse, err)
}

func (e *env) replacePassword(t *testing.T, user string, body openapi.UpdatePasswordKeyJSONRequestBody) result {
	t.Helper()
	r, err := e.svc.UpdatePasswordKey(e.ctx(user), openapi.UpdatePasswordKeyRequestObject{Body: &body})
	return render(t, r.VisitUpdatePasswordKeyResponse, err)
}

func (e *env) setVerifier(t *testing.T, user string, verifier []byte) result {
	t.Helper()
	r, err := e.svc.SetKeyVerifier(e.ctx(user), openapi.SetKeyVerifierRequestObject{Body: &openapi.SetKeyVerifierJSONRequestBody{Verifier: verifier}})
	return render(t, r.VisitSetKeyVerifierResponse, err)
}

// keyRow is the stored bundle, read straight from the table.
type keyRow struct {
	Params                                 string
	Salt, Password, Recovery, VerifierHash []byte
	UpdatedAtSet                           bool
}

func (e *env) keyRow(t *testing.T, user string) keyRow {
	t.Helper()
	var row keyRow
	err := e.pool.QueryRow(context.Background(),
		"SELECT kdf_params::text, kdf_salt, wrapped_key_password, wrapped_key_recovery, verifier_hash, updated_at IS NOT NULL FROM user_keys WHERE clerk_user_id = $1", user).
		Scan(&row.Params, &row.Salt, &row.Password, &row.Recovery, &row.VerifierHash, &row.UpdatedAtSet)
	if err != nil {
		t.Fatalf("read %s's key row: %v", user, err)
	}
	return row
}

func sameBundle(t *testing.T, res result, sent openapi.CreateKeysRequest, hasVerifier bool) {
	t.Helper()
	var got openapi.KeyBundle
	res.decode(t, &got)
	if got.Version != openapi.KeyBundleVersion(sent.Version) || got.KdfParams != sent.KdfParams ||
		!bytes.Equal(got.KdfSalt, sent.KdfSalt) || !bytes.Equal(got.WrappedKeyPassword, sent.WrappedKeyPassword) ||
		!bytes.Equal(got.WrappedKeyRecovery, sent.WrappedKeyRecovery) || got.HasVerifier != hasVerifier {
		t.Errorf("bundle = %+v, want the one sent with has_verifier %v", got, hasVerifier)
	}
	if strings.Contains(string(res.body), "hash") {
		t.Errorf("body names the stored hash: %s", res.body)
	}
}

// A bundle is created once, read back as sent, and stored as the bytes sent.
func TestDBKeyBundleCreateReadAndStoreAsSent(t *testing.T) {
	e := newEnv(t)
	e.getKeys(t, userA).expect(t, 404, "not found")

	sent := newBundle(nil)
	res := e.createKeys(t, userA, sent)
	res.expect(t, 201, "")
	sameBundle(t, res, sent, false)

	row := e.keyRow(t, userA)
	if !bytes.Equal(row.Salt, sent.KdfSalt) || !bytes.Equal(row.Password, sent.WrappedKeyPassword) ||
		!bytes.Equal(row.Recovery, sent.WrappedKeyRecovery) {
		t.Error("stored bytes differ from the bytes sent")
	}
	sameBundle(t, e.getKeys(t, userA), sent, false)

	// A second create, with other bytes or a verifier, is refused and changes nothing.
	e.createKeys(t, userA, newBundle(nil)).expect(t, 409, "key bundle already exists")
	e.createKeys(t, userA, newBundle(randomBytes(32))).expect(t, 409, "key bundle already exists")
	if !reflect.DeepEqual(e.keyRow(t, userA), row) {
		t.Error("a refused create changed the stored bundle")
	}
	sameBundle(t, e.getKeys(t, userA), sent, false)
}

// Each user has their own bundle. B gets 404 until B creates one, and B's calls
// never touch A's.
func TestDBKeyBundlesArePerUser(t *testing.T) {
	e := newEnv(t)
	a := newBundle(randomBytes(32))
	e.createKeys(t, userA, a).expect(t, 201, "")
	before := e.keyRow(t, userA)

	e.getKeys(t, userB).expect(t, 404, "not found")
	e.replacePassword(t, userB, newPasswordUpdate(nil)).expect(t, 404, "not found")
	e.setVerifier(t, userB, randomBytes(32)).expect(t, 404, "not found")
	if !reflect.DeepEqual(e.keyRow(t, userA), before) {
		t.Error("B's calls changed A's bundle")
	}

	b := newBundle(nil)
	e.createKeys(t, userB, b).expect(t, 201, "")
	sameBundle(t, e.getKeys(t, userB), b, false)
	sameBundle(t, e.getKeys(t, userA), a, true)
	if !reflect.DeepEqual(e.keyRow(t, userA), before) {
		t.Error("B creating a bundle changed A's")
	}
}

// Replacing the password copy swaps the salt, parameters and password copy,
// and keeps the recovery copy.
func TestDBReplacePasswordKeepsTheRecoveryCopy(t *testing.T) {
	e := newEnv(t)
	verifier := randomBytes(32)
	e.createKeys(t, userA, newBundle(verifier)).expect(t, 201, "")
	before := e.keyRow(t, userA)

	update := newPasswordUpdate(verifier)
	e.replacePassword(t, userA, update).expect(t, 200, "")

	after := e.keyRow(t, userA)
	if !bytes.Equal(after.Salt, update.KdfSalt) || !bytes.Equal(after.Password, update.WrappedKeyPassword) {
		t.Error("the new salt and password copy were not stored")
	}
	if after.Params == before.Params {
		t.Error("the new KDF parameters were not stored")
	}
	if !bytes.Equal(after.Recovery, before.Recovery) {
		t.Error("the recovery copy changed")
	}
	if !after.UpdatedAtSet {
		t.Error("updated_at is not set")
	}
}

// Once a bundle has a verifier, replacing the password copy needs the same one.
func TestDBVerifierGatesPasswordReplacement(t *testing.T) {
	e := newEnv(t)
	verifier := randomBytes(32)
	sent := newBundle(verifier)
	res := e.createKeys(t, userA, sent)
	res.expect(t, 201, "")
	sameBundle(t, res, sent, true)

	stored := e.keyRow(t, userA)
	if want := sha256.Sum256(verifier); !bytes.Equal(stored.VerifierHash, want[:]) {
		t.Error("stored verifier is not the SHA-256 of the one sent")
	}

	e.createKeys(t, userB, newBundle(nil)).expect(t, 201, "")
	for name, body := range map[string]openapi.UpdatePasswordKeyJSONRequestBody{
		"wrong verifier":   newPasswordUpdate(randomBytes(32)),
		"no verifier":      newPasswordUpdate(nil),
		"another bundle's": newPasswordUpdate(randomBytes(32)),
	} {
		t.Run(name, func(t *testing.T) {
			e.replacePassword(t, userA, body).expect(t, 403, "forbidden")
			if !reflect.DeepEqual(e.keyRow(t, userA), stored) {
				t.Error("a refused replacement changed the bundle")
			}
			sameBundle(t, e.getKeys(t, userA), sent, true)
		})
	}

	// B has no verifier, and B's calls with A's verifier do not reach A's row.
	e.replacePassword(t, userB, newPasswordUpdate(verifier)).expect(t, 200, "")
	if !reflect.DeepEqual(e.keyRow(t, userA), stored) {
		t.Error("B's call changed A's bundle")
	}

	update := newPasswordUpdate(verifier)
	res = e.replacePassword(t, userA, update)
	res.expect(t, 200, "")
	want := sent
	want.KdfParams, want.KdfSalt, want.WrappedKeyPassword = update.KdfParams, update.KdfSalt, update.WrappedKeyPassword
	sameBundle(t, res, want, true)
	got := e.keyRow(t, userA)
	if !bytes.Equal(got.Salt, update.KdfSalt) {
		t.Error("the right verifier did not replace the password copy")
	}
	if !bytes.Equal(got.VerifierHash, stored.VerifierHash) {
		t.Error("a replacement changed the stored verifier")
	}
}

// A bundle with no verifier is open until the first verifier lands. The first
// one wins, the same one again is fine, and a different one gets 409.
func TestDBVerifierBackfillFirstWriteWins(t *testing.T) {
	e := newEnv(t)
	e.createKeys(t, userA, newBundle(nil)).expect(t, 201, "")

	e.replacePassword(t, userA, newPasswordUpdate(nil)).expect(t, 200, "")
	var bundle openapi.KeyBundle
	e.getKeys(t, userA).decode(t, &bundle)
	if bundle.HasVerifier {
		t.Fatal("has_verifier is true before any verifier was set")
	}

	first, other := randomBytes(32), randomBytes(32)
	e.setVerifier(t, userA, first).expect(t, 204, "")
	stored := e.keyRow(t, userA)
	if want := sha256.Sum256(first); !bytes.Equal(stored.VerifierHash, want[:]) {
		t.Fatal("stored verifier is not the SHA-256 of the one sent")
	}

	e.setVerifier(t, userA, first).expect(t, 204, "")
	e.setVerifier(t, userA, other).expect(t, 409, "verifier already set")
	if got := e.keyRow(t, userA); !bytes.Equal(got.VerifierHash, stored.VerifierHash) {
		t.Error("a later verifier replaced the first")
	}

	e.replacePassword(t, userA, newPasswordUpdate(nil)).expect(t, 403, "forbidden")
	e.replacePassword(t, userA, newPasswordUpdate(first)).expect(t, 200, "")
}

// A password replacement can carry the first verifier for a bundle that has none.
func TestDBPasswordReplacementCanSetTheFirstVerifier(t *testing.T) {
	e := newEnv(t)
	e.createKeys(t, userA, newBundle(nil)).expect(t, 201, "")

	verifier := randomBytes(32)
	res := e.replacePassword(t, userA, newPasswordUpdate(verifier))
	res.expect(t, 200, "")
	var bundle openapi.KeyBundle
	res.decode(t, &bundle)
	if !bundle.HasVerifier {
		t.Error("has_verifier is false after the replacement carried a verifier")
	}
	if want := sha256.Sum256(verifier); !bytes.Equal(e.keyRow(t, userA).VerifierHash, want[:]) {
		t.Error("stored verifier is not the SHA-256 of the one sent")
	}
}
