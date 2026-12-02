# Cross-user isolation

Each user sees and changes only their own categories, items, and records. Every route must reject an ID that belongs to another user. After the attempt, the owner's data must be the same as before.

## Sub-features

- `iso-records-read`: User B cannot read user A's records through A's item ID.
- `iso-records-write`: User B cannot add a record to A's item, or update or delete A's record.
- `iso-items-write`: User B cannot update or delete A's item.
- `iso-categories-write`: User B cannot update or delete A's category.
- `iso-listing`: User B's list calls never return A's rows.

## How to get to it (user POV)

- User B signs in as usual. Then B changes a URL or a request so that it uses an ID that belongs to user A.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0, and the database is new.

Steps:

- **Run the whole journey.** Run `scripts/journeys/cross-user.sh`. User A creates a category, an item, and a record with the value `s3cret-A`. User B then makes eight calls against A's IDs and two list calls. Each line for B must say `ok: rejected with 404` or `ok: not visible`.
- **Check A's data.** At the end, the journey reads A's record through the API and through the database. The database line must show `pin|t|t`. That means the name is the same, the row is not deleted, and the stored value is not the plaintext.
- **Read the result.** The journey writes `<evidence>/cross-user.txt` and exits with 0 when every check passes.
- **Try one attack by hand.** Run `scripts/api.sh b good DELETE /records/<record ID>` with A's record ID. The status is `404` and the body is `{"message":"not found"}`. Then run `scripts/api.sh a good GET '/records?itemId=<item ID>'`. The record must still be in the list.

## Gotchas

- B gets the same `404 {"message":"not found"}` for A's ID as for an ID that does not exist, so the response does not show whether the ID exists. `expect_reject` requires exactly that line.
- A call that gets an error but still changed data is a failure. Always run the check of A's data, not only the status checks.
- Every query filters by `clerk_user_id` in SQL. Record queries join `items` to reach it. A query with no match returns `pgx.ErrNoRows`, and the handler turns that into 404. A change to any query needs the whole journey, not one route.
