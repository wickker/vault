package services

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"testing"

	"vault/openapi"
)

// Handlers that fail log with the user's ID and never log a value, a name or
// key bytes that a client sent.
func TestDBLogsCarryUserIDAndNeverTheSentValues(t *testing.T) {
	e := newEnv(t)
	cat := e.mustCategory(t, userA, "leak-cat")
	item := e.mustItem(t, userA, "leak-item", cat)
	record := e.mustRecord(t, userA, item, "leak-name", "leak-value")

	verifier := randomBytes(32)
	bundle := newBundle(verifier)
	e.createKeys(t, userA, bundle).expect(t, 201, "")

	// Paths that log: not found, a category that still has items, a refused verifier.
	e.updateRecord(t, userB, record, "leak-b-name", "leak-b-value", &v2).expect(t, 404, "")
	e.createRecord(t, userB, item, "leak-b-name", "leak-b-value", &v2).expect(t, 404, "")
	e.updateItem(t, userB, item, "leak-b-item", cat, &v2).expect(t, 404, "")
	e.deleteCategory(t, userA, cat).expect(t, 409, "")
	wrong := newPasswordUpdate(randomBytes(32))
	e.replacePassword(t, userA, wrong).expect(t, 403, "")

	logs := e.logs.Bytes()
	lines := bytes.Split(bytes.TrimSpace(logs), []byte("\n"))
	if len(lines) < 5 {
		t.Fatalf("only %d log lines, want one per failed call: %s", len(lines), logs)
	}
	for _, line := range lines {
		if !bytes.Contains(line, []byte(`"user_id":"user_`)) {
			t.Errorf("log line without a user_id: %s", line)
		}
	}

	secrets := []string{"leak-cat", "leak-item", "leak-name", "leak-value", "leak-b-name", "leak-b-value", "leak-b-item"}
	for _, b := range [][]byte{verifier, bundle.KdfSalt, bundle.WrappedKeyPassword, bundle.WrappedKeyRecovery, wrong.KdfSalt, wrong.WrappedKeyPassword} {
		secrets = append(secrets, base64.StdEncoding.EncodeToString(b), hex.EncodeToString(b))
	}
	sum := hashVerifier((*openapi.KeyVerifier)(&verifier))
	secrets = append(secrets, base64.StdEncoding.EncodeToString(sum), hex.EncodeToString(sum))
	for _, s := range secrets {
		if bytes.Contains(logs, []byte(s)) {
			t.Errorf("log contains %q", s)
		}
	}
}
