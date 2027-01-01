package services

import (
	"bytes"
	"encoding/base64"
	"slices"
	"testing"

	"vault/openapi"
)

func (e *env) listRecordTypes(t *testing.T, user string) []openapi.RecordType {
	t.Helper()
	res := e.getRecordTypes(t, user)
	res.expect(t, 200, "")
	var types []openapi.RecordType
	res.decode(t, &types)
	return types
}

func TestDBRecordTypesKeepTheSentNameAndHideSetting(t *testing.T) {
	e := newEnv(t)
	if got := e.getRecordTypes(t, userA); string(bytes.TrimSpace(got.body)) != "[]" {
		t.Errorf("list before any create = %s, want []", got.body)
	}

	names := []string{base64.StdEncoding.EncodeToString(randomBytes(48)), "  padded ü 'quoted'\n"}
	var want []openapi.RecordType
	for i, hidden := range []bool{true, false} {
		res := e.createRecordType(t, userA, names[i], hidden, &v2)
		res.expect(t, 201, "")
		var got openapi.RecordType
		res.decode(t, &got)
		sent := openapi.RecordType{Id: got.Id, Name: names[i], IsHidden: hidden, EncVersion: v2}
		if got != sent {
			t.Errorf("create returned %+v, want %+v", got, sent)
		}
		want = append(want, sent)
	}
	if got := e.listRecordTypes(t, userA); !slices.Equal(got, want) {
		t.Errorf("list = %+v, want %+v", got, want)
	}

	for i := range want {
		want[i].Name = base64.StdEncoding.EncodeToString(randomBytes(48))
		want[i].IsHidden = !want[i].IsHidden
		res := e.updateRecordType(t, userA, want[i].Id, want[i].Name, want[i].IsHidden, &v2)
		res.expect(t, 200, "")
		var got openapi.RecordType
		res.decode(t, &got)
		if got != want[i] {
			t.Errorf("update returned %+v, want %+v", got, want[i])
		}
	}
	if got := e.listRecordTypes(t, userA); !slices.Equal(got, want) {
		t.Errorf("list after updates = %+v, want %+v", got, want)
	}
}

func TestDBDeletedRecordTypeLeavesTheListAndIsNotFound(t *testing.T) {
	e := newEnv(t)
	doomed := e.mustRecordType(t, userA, "doomed")
	kept := e.mustRecordType(t, userA, "kept")

	e.deleteRecordType(t, userA, doomed).expect(t, 204, "")

	if got := e.listRecordTypes(t, userA); len(got) != 1 || got[0].Id != kept {
		t.Errorf("list after delete = %+v, want only the kept type", got)
	}
	e.deleteRecordType(t, userA, doomed).expect(t, 404, "not found")
	e.updateRecordType(t, userA, doomed, "n", false, &v2).expect(t, 404, "not found")
}

func TestDBRecordTypeLogsNeverHoldTheSentName(t *testing.T) {
	e := newEnv(t)
	id := e.mustRecordType(t, userA, "leak-type")

	e.updateRecordType(t, userB, id, "leak-b-type", false, &v2).expect(t, 404, "")
	e.deleteRecordType(t, userB, id).expect(t, 404, "")
	e.createRecordType(t, userA, "leak-v1-type", true, &v1).expect(t, 409, "")
	e.exec(t, "ALTER TABLE record_types ADD CONSTRAINT refuse_writes CHECK (false) NOT VALID")
	e.createRecordType(t, userA, "leak-failed-type", true, &v2).expect(t, 500, "")
	e.updateRecordType(t, userA, id, "leak-failed-update", true, &v2).expect(t, 500, "")

	logs := e.logs.Bytes()
	if !bytes.Contains(logs, []byte("Unable to create record type.")) {
		t.Fatalf("the failed create was not logged: %s", logs)
	}
	for _, line := range bytes.Split(bytes.TrimSpace(logs), []byte("\n")) {
		if !bytes.Contains(line, []byte(`"user_id":"user_`)) {
			t.Errorf("log line without a user_id: %s", line)
		}
		if bytes.Contains(line, []byte("leak-")) {
			t.Errorf("log line holds a sent name: %s", line)
		}
	}
}
