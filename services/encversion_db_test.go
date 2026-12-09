package services

import (
	"encoding/base64"
	"strings"
	"testing"

	"vault/openapi"
)

// The browser sends ciphertext. The server stores each name and value exactly
// as sent, and returns it unchanged.
func TestDBVersionTwoBytesAreStoredAsSent(t *testing.T) {
	e := newEnv(t)
	sent := []string{
		base64.StdEncoding.EncodeToString(randomBytes(48)),
		base64.StdEncoding.EncodeToString([]byte{0xfb, 0xff, 0xbf}), // "+/+/" in the alphabet
		"  padded, with 'quotes' and a \"double\" one\n",
		"unicode: ü ✓ 🔑",
		strings.Repeat("long", 200), // over the 255 limit that applies to version 1
	}
	cat := e.mustCategory(t, userA, sent[0])
	item := e.mustItem(t, userA, sent[1], cat)

	for i, value := range sent {
		name := sent[(i+1)%len(sent)]
		id := e.mustRecord(t, userA, item, name, value)
		if got := e.text(t, "SELECT value FROM records WHERE id = $1", id); got != value {
			t.Errorf("stored value = %q, want the string sent %q", got, value)
		}
		if got := e.text(t, "SELECT name FROM records WHERE id = $1", id); got != name {
			t.Errorf("stored name = %q, want %q", got, name)
		}
		if got := e.count(t, "SELECT enc_version FROM records WHERE id = $1", id); got != 2 {
			t.Errorf("stored enc_version = %d, want 2", got)
		}

		changed := value + "-updated"
		e.updateRecord(t, userA, id, name, changed, &v2).expect(t, 200, "")
		if got := e.text(t, "SELECT value FROM records WHERE id = $1", id); got != changed {
			t.Errorf("stored value after update = %q, want %q", got, changed)
		}
	}

	if got := e.text(t, "SELECT name FROM categories WHERE id = $1", cat); got != sent[0] {
		t.Errorf("stored category name = %q, want %q", got, sent[0])
	}
	if got := e.text(t, "SELECT name FROM items WHERE id = $1", item); got != sent[1] {
		t.Errorf("stored item name = %q, want %q", got, sent[1])
	}

	var read openapi.GetRecordsByItem200JSONResponse
	e.getRecords(t, userA, item).decode(t, &read)
	if read.Name != sent[1] || len(read.Records) != len(sent) {
		t.Fatalf("read back item %q with %d records, want %q with %d", read.Name, len(read.Records), sent[1], len(sent))
	}
	got := map[string]bool{}
	for _, r := range read.Records {
		got[r.Value] = true
	}
	for _, value := range sent {
		if !got[value+"-updated"] {
			t.Errorf("read does not return %q", value+"-updated")
		}
	}
}

// A write with version 1, or with no version, gets 409 for every user and
// changes nothing. The check runs before any lookup.
func TestDBVersionOneWritesGet409AndChangeNothing(t *testing.T) {
	e := newEnv(t)
	cat := e.mustCategory(t, userA, "orig-cat")
	item := e.mustItem(t, userA, "orig-item", cat)
	record := e.mustRecord(t, userA, item, "orig-name", "orig-value")
	e.createKeys(t, userA, newBundle(nil)).expect(t, 201, "")

	long := strings.Repeat("x", 300)
	writes := []struct {
		name string
		do   func(user string, v *openapi.EncVersion) result
	}{
		{"create category", func(u string, v *openapi.EncVersion) result { return e.createCategory(t, u, long, v) }},
		{"update category", func(u string, v *openapi.EncVersion) result { return e.updateCategory(t, u, cat, "new", v) }},
		{"create item", func(u string, v *openapi.EncVersion) result { return e.createItem(t, u, "new", cat, v) }},
		{"update item", func(u string, v *openapi.EncVersion) result { return e.updateItem(t, u, item, "new", cat, v) }},
		{"create record", func(u string, v *openapi.EncVersion) result { return e.createRecord(t, u, item, "new", "new", v) }},
		{"update record", func(u string, v *openapi.EncVersion) result { return e.updateRecord(t, u, record, "new", "new", v) }},
	}
	// userA owns the rows and has a key bundle. userB has neither.
	for _, user := range []string{userA, userB} {
		for _, w := range writes {
			for name, v := range map[string]*openapi.EncVersion{"version 1": &v1, "no version": nil} {
				t.Run(user+", "+w.name+", "+name, func(t *testing.T) {
					w.do(user, v).expect(t, 409, staleClientMessage)
				})
			}
		}
	}

	for table, want := range map[string]int64{"categories": 1, "items": 1, "records": 1} {
		if got := e.count(t, "SELECT count(*) FROM "+table); got != want {
			t.Errorf("%s holds %d rows, want %d", table, got, want)
		}
	}
	if got := e.text(t, "SELECT name FROM categories WHERE id = $1", cat); got != "orig-cat" {
		t.Errorf("category name = %q, want orig-cat", got)
	}
	if got := e.text(t, "SELECT name FROM items WHERE id = $1", item); got != "orig-item" {
		t.Errorf("item name = %q, want orig-item", got)
	}
	if got := e.text(t, "SELECT name || '/' || value FROM records WHERE id = $1", record); got != "orig-name/orig-value" {
		t.Errorf("record = %q, want orig-name/orig-value", got)
	}

	e.createCategory(t, userA, "version 2 works", &v2).expect(t, 201, "")
}

// Rows from before the redesign read back as stored. A version 2 update moves
// one to version 2. Search matches version 1 names and always returns version 2.
func TestDBVersionOneRowsReadAsStored(t *testing.T) {
	e := newEnv(t)
	e.exec(t, "INSERT INTO categories (name, color, clerk_user_id, enc_version) VALUES ('Legacy cat', '#abc', $1, 1)", userA)
	e.exec(t, "INSERT INTO items (name, clerk_user_id, category_id, enc_version) VALUES ('Legacy item', $1, 1, 1)", userA)
	e.exec(t, "INSERT INTO records (name, value, item_id, enc_version) VALUES ('login', 'plain-value', 1, 1)")
	e.mustItem(t, userA, "ciphertext", 1)

	var cats []openapi.Category
	e.getCategories(t, userA).decode(t, &cats)
	if len(cats) != 1 || cats[0].Name != "Legacy cat" || cats[0].EncVersion != v1 {
		t.Errorf("categories = %+v, want the legacy one at version 1", cats)
	}

	phrase := func(p string) []openapi.Item {
		var items []openapi.Item
		e.getItems(t, userA, openapi.GetItemsParams{SearchPhrase: &p}).decode(t, &items)
		return items
	}
	if got := phrase("Legacy"); len(got) != 2 {
		t.Errorf("search for a version 1 name returned %+v, want both items", got)
	}
	got := phrase("no-such-name")
	if len(got) != 1 || got[0].EncVersion != v2 {
		t.Errorf("search for no match returned %+v, want only the version 2 item", got)
	}

	var read openapi.GetRecordsByItem200JSONResponse
	e.getRecords(t, userA, 1).decode(t, &read)
	if len(read.Records) != 1 || read.Records[0].Value != "plain-value" || read.Records[0].EncVersion != v1 {
		t.Fatalf("records = %+v, want plain-value at version 1", read.Records)
	}

	e.updateRecord(t, userA, 1, "login", "now-ciphertext", &v2).expect(t, 200, "")
	e.getRecords(t, userA, 1).decode(t, &read)
	if read.Records[0].Value != "now-ciphertext" || read.Records[0].EncVersion != v2 {
		t.Errorf("record after a version 2 update = %+v", read.Records[0])
	}
}
