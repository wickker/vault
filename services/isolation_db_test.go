package services

import (
	"testing"

	"vault/openapi"
)

func TestDBOtherUsersRowsAreNotFound(t *testing.T) {
	e := newEnv(t)
	aCat := e.mustCategory(t, userA, "a-cat")
	aItem := e.mustItem(t, userA, "a-item", aCat)
	aRecord := e.mustRecord(t, userA, aItem, "a-name", "s3cret-A")
	bCat := e.mustCategory(t, userB, "b-cat")
	bItem := e.mustItem(t, userB, "b-item", bCat)
	aType := e.mustRecordType(t, userA, "a-type")
	bRecord := e.mustRecord(t, userB, bItem, "b-name", "b-value")

	attacks := []struct {
		name string
		do   func() result
	}{
		{"read A's records", func() result { return e.getRecords(t, userB, aItem) }},
		{"create a record on A's item", func() result { return e.createRecord(t, userB, aItem, "n", "v", &v2) }},
		{"update A's record", func() result { return e.updateRecord(t, userB, aRecord, "n", "v", &v2) }},
		{"delete A's record", func() result { return e.deleteRecord(t, userB, aRecord) }},
		{"update A's item", func() result { return e.updateItem(t, userB, aItem, "n", bCat, &v2) }},
		{"delete A's item", func() result { return e.deleteItem(t, userB, aItem) }},
		{"create an item in A's category", func() result { return e.createItem(t, userB, "n", aCat, &v2) }},
		{"move B's item into A's category", func() result { return e.updateItem(t, userB, bItem, "n", aCat, &v2) }},
		{"update A's category", func() result { return e.updateCategory(t, userB, aCat, "n", &v2) }},
		{"delete A's category", func() result { return e.deleteCategory(t, userB, aCat) }},
		{"update A's record type", func() result { return e.updateRecordType(t, userB, aType, "n", false, &v2) }},
		{"delete A's record type", func() result { return e.deleteRecordType(t, userB, aType) }},
		{"create a record with A's record type", func() result { return e.createTypedRecord(t, userB, bItem, typeID(aType)) }},
		{"put A's record type on B's record", func() result { return e.updateTypedRecord(t, userB, bRecord, "v", typeID(aType)) }},
		{"read an ID that does not exist", func() result { return e.getRecords(t, userB, 9999) }},
	}
	for _, a := range attacks {
		t.Run(a.name, func(t *testing.T) {
			a.do().expect(t, 404, "not found")
		})
	}

	var cats []openapi.Category
	e.getCategories(t, userA).decode(t, &cats)
	if len(cats) != 1 || cats[0].Name != "a-cat" {
		t.Errorf("A's categories = %+v, want only a-cat", cats)
	}
	var items []openapi.Item
	e.getItems(t, userA, openapi.GetItemsParams{}).decode(t, &items)
	if len(items) != 1 || items[0].Name != "a-item" || items[0].CategoryId != aCat {
		t.Errorf("A's items = %+v, want only a-item in a-cat", items)
	}
	var item openapi.GetRecordsByItem200JSONResponse
	e.getRecords(t, userA, aItem).decode(t, &item)
	if len(item.Records) != 1 || item.Records[0].Value != "s3cret-A" {
		t.Errorf("A's records = %+v, want the one record with the value A sent", item.Records)
	}
	if got := e.listRecordTypes(t, userA); len(got) != 1 || got[0].Name != "a-type" || !got[0].IsHidden {
		t.Errorf("A's record types = %+v, want only a-type, still hidden", got)
	}
	if got := e.listRecordTypes(t, userB); len(got) != 0 {
		t.Errorf("B's record types = %+v, want none", got)
	}
	if got := e.count(t, "SELECT count(*) FROM categories WHERE deleted_at IS NOT NULL") +
		e.count(t, "SELECT count(*) FROM items WHERE deleted_at IS NOT NULL") +
		e.count(t, "SELECT count(*) FROM records WHERE deleted_at IS NOT NULL") +
		e.count(t, "SELECT count(*) FROM record_types WHERE deleted_at IS NOT NULL"); got != 0 {
		t.Errorf("%d rows were soft-deleted by B", got)
	}
	if got := e.count(t, "SELECT count(*) FROM records WHERE record_type_id IS NOT NULL"); got != 0 {
		t.Errorf("%d records point at a type after B's attacks", got)
	}
	if got := e.count(t, "SELECT category_id FROM items WHERE id = $1", bItem); got != int64(bCat) {
		t.Errorf("B's item moved to category %d, want %d", got, bCat)
	}
}

func TestDBListsHoldOnlyTheCallersRows(t *testing.T) {
	e := newEnv(t)
	aCat := e.mustCategory(t, userA, "a-cat")
	e.mustItem(t, userA, "a-item", aCat)
	bCat := e.mustCategory(t, userB, "b-cat")
	e.mustItem(t, userB, "b-item", bCat)

	var cats []openapi.Category
	e.getCategories(t, userB).decode(t, &cats)
	if len(cats) != 1 || cats[0].Id != bCat {
		t.Errorf("B's categories = %+v, want only B's", cats)
	}
	var items []openapi.Item
	e.getItems(t, userB, openapi.GetItemsParams{}).decode(t, &items)
	if len(items) != 1 || items[0].Name != "b-item" {
		t.Errorf("B's items = %+v, want only b-item", items)
	}
	filtered := e.getItems(t, userB, openapi.GetItemsParams{CategoryId: &aCat})
	filtered.expect(t, 200, "")
	items = nil
	filtered.decode(t, &items)
	if len(items) != 0 {
		t.Errorf("B filtering on A's category got %+v, want none", items)
	}
}
