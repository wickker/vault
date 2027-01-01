# Cross-user isolation

Each user sees and changes only their own categories, items, records, and record types. Every route must reject an ID that belongs to another user. After the attempt, the owner's data must be the same as before.

## Sub-features

- `iso-records-read`: User B cannot read user A's records through A's item ID.
- `iso-records-write`: User B cannot add a record to A's item, or update or delete A's record.
- `iso-items-write`: User B cannot update or delete A's item. B also cannot create an item in A's category, or move B's own item into it.
- `iso-categories-write`: User B cannot update or delete A's category.
- `iso-record-types-write`: User B cannot update or delete A's record type, or point a record at it.
- `iso-listing`: User B's list calls never return A's rows, including a filter on A's category ID.

Proof for the first five: `TestDBOtherUsersRowsAreNotFound` in `services/isolation_db_test.go`. It makes 15 calls as B, one of them on an ID that does not exist, and then checks A's rows and B's item in the database. Proof for `iso-listing`: `TestDBListsHoldOnlyTheCallersRows` for categories and items, and `TestDBOtherUsersRowsAreNotFound` for record types. With two real tokens, `journeys/smoke.sh` checks the same two ideas end to end: B gets 404 on A's records, B's category list has none of A's, and A's record is intact. Its record types section also checks that B's list of types is empty and that B gets 404 on a `PUT` or `DELETE` of A's type.

## How to get to it (user POV)

- User B signs in as usual. Then B changes a URL or a request so that it uses an ID that belongs to user A.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0, and the database is new.

Steps:

- **Run the rules.** Run `make test-db`. `TestDBOtherUsersRowsAreNotFound` and `TestDBListsHoldOnlyTheCallersRows` must pass.
- **Run the end-to-end path.** Run `scripts/journeys/smoke.sh`. In the section "user B, with a real token of its own", steps `b-reads-records` (B lists the records of A's item) and `b-deletes-record` must say `ok: status 404` and `ok: body`, `b-lists-categories` must hold none of A's categories, and `a-record-intact` must read A's record back unchanged. The journey writes `<evidence>/smoke.txt` and exits with 0 when every check passes.
- **Try one attack by hand.** Run `scripts/api.sh b good DELETE /records/<record ID>` with A's record ID. The status is `404` and the body is `{"message":"not found"}`. Then run `scripts/api.sh a good GET '/records?itemId=<item ID>'`. The record must still be in the list.
- **Filter by A's category.** Run `scripts/api.sh b good GET '/items?order_by=name_asc&category_id=<A's category ID>'`. The status is `200` and the body is `[]`. No test or journey makes this call by hand. `TestDBListsHoldOnlyTheCallersRows` covers it.

## Gotchas

- B gets the same `404 {"message":"not found"}` for A's ID as for an ID that does not exist, so the response does not show whether the ID exists. `TestDBOtherUsersRowsAreNotFound` requires exactly that status and message, and includes an ID that does not exist.
- Every attack body must carry `"enc_version":2`. Without it B gets `409`, because the version check runs before the ownership lookup, and the 404 path is never reached.
- A call that gets an error but still changed data is a failure. Always run the check of A's data, not only the status checks.
- Every read, update, and delete filters by `clerk_user_id` in SQL. Record queries join `items` to reach it. The `CreateRecord` insert has no owner filter, so `services/records.go` first loads the item with `GetItem`, which does. `CreateItem` inserts only when the category is the caller's, and `UpdateItem` checks that both the item and the new category are the caller's, so B's item writes into A's category get 404. A query with no match returns `pgx.ErrNoRows`, and the handler turns that into 404. A change to any query needs `make test-db` in full, not one test.
