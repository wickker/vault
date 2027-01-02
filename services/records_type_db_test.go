package services

import (
	"fmt"
	"testing"

	"github.com/oapi-codegen/nullable"
	"vault/openapi"
)

type typeField = nullable.Nullable[int32]

var (
	missing   typeField
	nullField = nullable.NewNullNullable[int32]()
)

func typeID(id int32) typeField { return nullable.NewNullableWithValue(id) }

func (e *env) createTypedRecord(t *testing.T, user string, itemID int32, recordType typeField) result {
	t.Helper()
	r, err := e.svc.CreateRecord(e.ctx(user), openapi.CreateRecordRequestObject{Body: &openapi.CreateRecordJSONRequestBody{Name: "n", Value: "v", ItemId: itemID, EncVersion: &v2, RecordTypeId: recordType}})
	return render(t, r.VisitCreateRecordResponse, err)
}

func (e *env) updateTypedRecord(t *testing.T, user string, id int32, value string, recordType typeField) result {
	t.Helper()
	r, err := e.svc.UpdateRecord(e.ctx(user), openapi.UpdateRecordRequestObject{RecordId: id, Body: &openapi.UpdateRecordJSONRequestBody{Name: "n", Value: value, EncVersion: &v2, RecordTypeId: recordType}})
	return render(t, r.VisitUpdateRecordResponse, err)
}

func (e *env) mustTypedRecord(t *testing.T, user string, itemID int32, recordType typeField) int32 {
	t.Helper()
	res := e.createTypedRecord(t, user, itemID, recordType)
	res.expect(t, 201, "")
	var c created
	res.decode(t, &c)
	return c.Id
}

// typeOf formats the record_type a response holds, so that a test can tell null from a missing field.
func typeOf(t *testing.T, record map[string]any) string {
	t.Helper()
	v, ok := record["record_type"]
	if !ok {
		t.Fatalf("record without record_type: %v", record)
	}
	if v == nil {
		return "null"
	}
	m := v.(map[string]any)
	return fmt.Sprintf("%v|%v|%v|%v", m["id"], m["name"], m["is_hidden"], m["enc_version"])
}

func hiddenType(id int32, name string) string { return fmt.Sprintf("%d|%s|true|2", id, name) }

func (r result) recordType(t *testing.T) string {
	t.Helper()
	var record map[string]any
	r.decode(t, &record)
	return typeOf(t, record)
}

func (e *env) storedType(t *testing.T, user string, itemID, recordID int32) string {
	t.Helper()
	res := e.getRecords(t, user, itemID)
	res.expect(t, 200, "")
	var body struct{ Records []map[string]any }
	res.decode(t, &body)
	for _, record := range body.Records {
		if record["id"] == float64(recordID) {
			return typeOf(t, record)
		}
	}
	t.Fatalf("record %d is not in item %d: %s", recordID, itemID, res.body)
	return ""
}

func (e *env) rows(t *testing.T) string {
	t.Helper()
	return e.text(t, "SELECT coalesce(string_agg(concat_ws('|', id, value, coalesce(record_type_id, -1)), ',' ORDER BY id), '') FROM records")
}

func (e *env) recordCounts(t *testing.T, user string) map[int32]int32 {
	t.Helper()
	res := e.getRecordTypes(t, user)
	res.expect(t, 200, "")
	var types []openapi.RecordTypeWithCount
	res.decode(t, &types)
	counts := map[int32]int32{}
	for _, recordType := range types {
		counts[recordType.Id] = recordType.RecordCount
	}
	return counts
}

func TestDBRecordTypeIsSetKeptAndCleared(t *testing.T) {
	e := newEnv(t)
	item := e.mustItem(t, userA, "item", e.mustCategory(t, userA, "cat"))
	first := e.mustRecordType(t, userA, "first")
	second := e.mustRecordType(t, userA, "second")

	for _, builtIn := range []typeField{missing, nullField} {
		res := e.createTypedRecord(t, userA, item, builtIn)
		res.expect(t, 201, "")
		if got := res.recordType(t); got != "null" {
			t.Errorf("create without a type returned record_type %s, want null", got)
		}
	}

	res := e.createTypedRecord(t, userA, item, typeID(first))
	res.expect(t, 201, "")
	var record created
	res.decode(t, &record)
	if got, want := res.recordType(t), hiddenType(first, "first"); got != want {
		t.Errorf("create returned record_type %s, want %s", got, want)
	}

	steps := []struct {
		name  string
		field typeField
		want  string
	}{
		{"a missing field keeps the type", missing, hiddenType(first, "first")},
		{"a number changes the type", typeID(second), hiddenType(second, "second")},
		{"null clears the type", nullField, "null"},
		{"a missing field keeps no type", missing, "null"},
		{"a number sets the type", typeID(first), hiddenType(first, "first")},
	}
	for i, step := range steps {
		value := fmt.Sprintf("value-%d", i)
		res := e.updateTypedRecord(t, userA, record.Id, value, step.field)
		res.expect(t, 200, "")
		if got := res.recordType(t); got != step.want {
			t.Errorf("%s: update returned record_type %s, want %s", step.name, got, step.want)
		}
		if got := e.storedType(t, userA, item, record.Id); got != step.want {
			t.Errorf("%s: read record_type %s, want %s", step.name, got, step.want)
		}
		if got := e.text(t, "SELECT value FROM records WHERE id = $1", record.Id); got != value {
			t.Errorf("%s: stored value = %q, want %q", step.name, got, value)
		}
	}
}

func TestDBUnusableRecordTypeGets404AndWritesNothing(t *testing.T) {
	e := newEnv(t)
	item := e.mustItem(t, userA, "item", e.mustCategory(t, userA, "cat"))
	own := e.mustRecordType(t, userA, "own")
	untyped := e.mustTypedRecord(t, userA, item, missing)
	typed := e.mustTypedRecord(t, userA, item, typeID(own))
	deleted := e.mustRecordType(t, userA, "deleted")
	e.deleteRecordType(t, userA, deleted).expect(t, 204, "")
	others := e.mustRecordType(t, userB, "others")

	before := e.rows(t)
	for name, id := range map[string]int32{"another user's": others, "deleted": deleted, "unknown": 9999, "zero": 0} {
		t.Run(name, func(t *testing.T) {
			e.createTypedRecord(t, userA, item, typeID(id)).expect(t, 404, "not found")
			e.updateTypedRecord(t, userA, untyped, "changed", typeID(id)).expect(t, 404, "not found")
			e.updateTypedRecord(t, userA, typed, "changed", typeID(id)).expect(t, 404, "not found")
		})
	}
	if got := e.rows(t); got != before {
		t.Errorf("records = %s, want %s", got, before)
	}
}

func TestDBRecordWithDeletedTypeReadsBackAndStaysEditable(t *testing.T) {
	e := newEnv(t)
	item := e.mustItem(t, userA, "item", e.mustCategory(t, userA, "cat"))
	doomed := e.mustRecordType(t, userA, "doomed")
	record := e.mustTypedRecord(t, userA, item, typeID(doomed))
	e.deleteRecordType(t, userA, doomed).expect(t, 204, "")
	want := hiddenType(doomed, "doomed")

	if got := e.storedType(t, userA, item, record); got != want {
		t.Errorf("read record_type %s, want %s", got, want)
	}
	for _, field := range []typeField{typeID(doomed), missing} {
		res := e.updateTypedRecord(t, userA, record, "edited", field)
		res.expect(t, 200, "")
		if got := res.recordType(t); got != want {
			t.Errorf("update returned record_type %s, want %s", got, want)
		}
	}

	e.updateTypedRecord(t, userA, record, "edited", nullField).expect(t, 200, "")
	e.updateTypedRecord(t, userA, record, "again", typeID(doomed)).expect(t, 404, "not found")
	if got := e.storedType(t, userA, item, record); got != "null" {
		t.Errorf("read record_type %s after leaving the deleted type, want null", got)
	}
}

func TestDBRenamedRecordTypeShowsOnEveryRecord(t *testing.T) {
	e := newEnv(t)
	cat := e.mustCategory(t, userA, "cat")
	recordType := e.mustRecordType(t, userA, "before")
	records := map[int32]int32{}
	for _, name := range []string{"one", "two"} {
		item := e.mustItem(t, userA, name, cat)
		records[item] = e.mustTypedRecord(t, userA, item, typeID(recordType))
	}

	e.updateRecordType(t, userA, recordType, "after", false, &v2).expect(t, 200, "")

	want := fmt.Sprintf("%d|after|false|2", recordType)
	for item, record := range records {
		if got := e.storedType(t, userA, item, record); got != want {
			t.Errorf("item %d: record_type %s, want %s", item, got, want)
		}
	}
}

func TestDBRecordCountHoldsOnlyLiveRecordsInLiveItems(t *testing.T) {
	e := newEnv(t)
	cat := e.mustCategory(t, userA, "cat")
	one := e.mustItem(t, userA, "one", cat)
	two := e.mustItem(t, userA, "two", cat)
	gone := e.mustItem(t, userA, "gone", cat)
	used := e.mustRecordType(t, userA, "used")
	unused := e.mustRecordType(t, userA, "unused")
	e.mustTypedRecord(t, userA, one, typeID(used))
	e.mustTypedRecord(t, userA, two, typeID(used))
	doomed := e.mustTypedRecord(t, userA, one, typeID(used))
	e.mustTypedRecord(t, userA, gone, typeID(used))
	e.deleteRecord(t, userA, doomed).expect(t, 204, "")
	// Only the item is marked, so that the count has to look at the item as well as the record.
	e.exec(t, "UPDATE items SET deleted_at = NOW() WHERE id = $1", gone)
	bItem := e.mustItem(t, userB, "b-item", e.mustCategory(t, userB, "b-cat"))
	e.mustTypedRecord(t, userB, bItem, typeID(e.mustRecordType(t, userB, "b-type")))

	// The API refuses this link, so only a direct edit of the database can make it.
	stray := e.mustTypedRecord(t, userB, bItem, missing)
	e.exec(t, "UPDATE records SET record_type_id = $1 WHERE id = $2", used, stray)

	got := e.recordCounts(t, userA)
	if len(got) != 2 || got[used] != 2 || got[unused] != 0 {
		t.Errorf("record counts = %v, want %d:2 and %d:0", got, used, unused)
	}
	if got := e.storedType(t, userB, bItem, stray); got != "null" {
		t.Errorf("B reads A's type: %s", got)
	}
}
