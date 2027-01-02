package services

import (
	"testing"

	"vault/openapi"
)

func TestDBItemDatesAreFixedWidthRFC3339(t *testing.T) {
	e := newEnv(t)
	e.exec(t, "ALTER TABLE items ALTER COLUMN created_at SET DEFAULT '2026-12-13 11:06:39.92661'")
	const want = "2026-12-13T11:06:39.926610Z"
	cat := e.mustCategory(t, userA, "cat")

	var item openapi.Item
	res := e.createItem(t, userA, "item", cat, &v2)
	res.expect(t, 201, "")
	res.decode(t, &item)
	if item.CreatedAt != want {
		t.Errorf("created item's created_at = %q, want %q", item.CreatedAt, want)
	}

	res = e.updateItem(t, userA, item.Id, "renamed", cat, &v2)
	res.expect(t, 200, "")
	res.decode(t, &item)
	if item.CreatedAt != want {
		t.Errorf("updated item's created_at = %q, want %q", item.CreatedAt, want)
	}

	var items []openapi.Item
	res = e.getItems(t, userA, openapi.GetItemsParams{})
	res.expect(t, 200, "")
	res.decode(t, &items)
	if len(items) != 1 || items[0].CreatedAt != want {
		t.Errorf("listed items = %+v, want one with created_at %q", items, want)
	}
}
