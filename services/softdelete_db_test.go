package services

import (
	"testing"

	"vault/openapi"
)

// A category with live items cannot be deleted. Once its items are deleted it can.
func TestDBCategoryWithItemsCannotBeDeleted(t *testing.T) {
	e := newEnv(t)
	cat := e.mustCategory(t, userA, "cat")
	item := e.mustItem(t, userA, "item", cat)

	e.deleteCategory(t, userA, cat).expect(t, 409, "category still has items associated with it")
	var cats []openapi.Category
	e.getCategories(t, userA).decode(t, &cats)
	if len(cats) != 1 {
		t.Errorf("categories after the refused delete = %+v, want the category still listed", cats)
	}
	if e.softDeleted(t, "categories", cat) {
		t.Error("the refused delete still set deleted_at")
	}

	e.deleteItem(t, userA, item).expect(t, 204, "")
	e.deleteCategory(t, userA, cat).expect(t, 204, "")
	cats = nil
	e.getCategories(t, userA).decode(t, &cats)
	if len(cats) != 0 {
		t.Errorf("categories after delete = %+v, want none", cats)
	}
}

// Deletes keep the row and set deleted_at. A deleted row is gone from reads
// and cannot be changed, deleted again, or used as a parent.
func TestDBDeletesAreSoft(t *testing.T) {
	e := newEnv(t)
	emptyCat := e.mustCategory(t, userA, "empty-cat")
	cat := e.mustCategory(t, userA, "cat")
	item := e.mustItem(t, userA, "item", cat)
	record := e.mustRecord(t, userA, item, "name", "value")

	liveItem := e.mustItem(t, userA, "live-item", cat)
	keptRecord := e.mustRecord(t, userA, liveItem, "kept", "1")
	deletedRecord := e.mustRecord(t, userA, liveItem, "deleted", "2")

	e.deleteRecord(t, userA, record).expect(t, 204, "")
	e.deleteRecord(t, userA, deletedRecord).expect(t, 204, "")
	e.deleteItem(t, userA, item).expect(t, 204, "")

	var live openapi.GetRecordsByItem200JSONResponse
	e.getRecords(t, userA, liveItem).decode(t, &live)
	if len(live.Records) != 1 || live.Records[0].Id != keptRecord {
		t.Errorf("live item's records after one delete = %+v, want only the kept one", live.Records)
	}
	e.deleteCategory(t, userA, emptyCat).expect(t, 204, "")

	for _, row := range []struct {
		table string
		id    int32
	}{{"records", record}, {"items", item}, {"categories", emptyCat}} {
		if !e.softDeleted(t, row.table, row.id) {
			t.Errorf("%s %d: row is missing or has no deleted_at", row.table, row.id)
		}
	}

	var items []openapi.Item
	e.getItems(t, userA, openapi.GetItemsParams{}).decode(t, &items)
	if len(items) != 1 || items[0].Id != liveItem {
		t.Errorf("items after delete = %+v, want only the live one", items)
	}
	var cats []openapi.Category
	e.getCategories(t, userA).decode(t, &cats)
	if len(cats) != 1 || cats[0].Id != cat {
		t.Errorf("categories after delete = %+v, want only the one that was not deleted", cats)
	}

	gone := map[string]result{
		"read records of a deleted item": e.getRecords(t, userA, item),
		"delete the record again":        e.deleteRecord(t, userA, record),
		"update the deleted record":      e.updateRecord(t, userA, record, "n", "v", &v2),
		"create a record on the item":    e.createRecord(t, userA, item, "n", "v", &v2),
		"delete the item again":          e.deleteItem(t, userA, item),
		"update the deleted item":        e.updateItem(t, userA, item, "n", cat, &v2),
		"delete the category again":      e.deleteCategory(t, userA, emptyCat),
		"update the deleted category":    e.updateCategory(t, userA, emptyCat, "n", &v2),
		"create an item in the category": e.createItem(t, userA, "n", emptyCat, &v2),
		"move an item into it":           e.updateItem(t, userA, e.mustItem(t, userA, "live", cat), "n", emptyCat, &v2),
	}
	for name, res := range gone {
		t.Run(name, func(t *testing.T) { res.expect(t, 404, "not found") })
	}
}

// Deleting an item soft-deletes its records in the same step and leaves other
// items' records alone.
func TestDBDeletingAnItemDeletesItsRecords(t *testing.T) {
	e := newEnv(t)
	cat := e.mustCategory(t, userA, "cat")
	doomed := e.mustItem(t, userA, "doomed", cat)
	kept := e.mustItem(t, userA, "kept", cat)
	r1 := e.mustRecord(t, userA, doomed, "one", "1")
	r2 := e.mustRecord(t, userA, doomed, "two", "2")
	r3 := e.mustRecord(t, userA, kept, "three", "3")

	e.deleteItem(t, userA, doomed).expect(t, 204, "")

	for _, id := range []int32{r1, r2} {
		if !e.softDeleted(t, "records", id) {
			t.Errorf("record %d of the deleted item has no deleted_at", id)
		}
	}
	if e.softDeleted(t, "records", r3) {
		t.Error("a record of another item was deleted")
	}
	var read openapi.GetRecordsByItem200JSONResponse
	e.getRecords(t, userA, kept).decode(t, &read)
	if len(read.Records) != 1 || read.Records[0].Id != r3 {
		t.Errorf("kept item's records = %+v, want only the third", read.Records)
	}
}
