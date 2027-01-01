# Records

Records are the secrets. Each record is a name and a value under an item, such as the name `password` with the value `hunter2`, and it can point at one of the user's [record types](record-types.md). The user can create, read, update, and delete records. The browser encrypts each value before it sends it. The server stores it exactly as sent, and the logs must never contain a value.

## Sub-features

- `rec-create`: Add a record to an item that the user owns. The body needs `enc_version` 2. The response returns the value as sent. Proof: `TestDBOtherUsersRowsAreNotFound` (another user's item gets 404), and `journeys/smoke.sh` step `create-record`.
- `rec-read`: `GET /records?itemId=` returns the item and its records exactly as stored, sorted by name. Proof: `TestDBVersionTwoBytesAreStoredAsSent`, and `smoke.sh` steps `read-records` and `read-mixed`. `read-mixed` checks that its two records come back in name order.
- `rec-update`: Change the name and the value. Proof: `TestDBVersionTwoBytesAreStoredAsSent`, and `smoke.sh` step `update-record` with a database check.
- `rec-type`: A create or update accepts `record_type_id`, and every record in a response has `record_type`, the whole type or null. On an update, a number sets the type, null clears it, and a missing field leaves it. Proof: `TestDBRecordTypeIsSetKeptAndCleared`, and `smoke.sh` steps `create-typed-record`, `edit-value-only`, `send-null-type` and `read-typed-record`.
- `rec-type-refused`: The type must be the user's own live type. Anything else gets `404` and writes nothing. The one exception is an update that sends the deleted type the record already has. Proof: `TestDBUnusableRecordTypeGets404AndWritesNothing`, `TestDBRecordWithDeletedTypeReadsBackAndStaysEditable`, `TestDBOtherUsersRowsAreNotFound`, and `smoke.sh` steps `edit-record-with-deleted-type` and `new-record-with-deleted-type`.
- `rec-delete`: Soft-delete one record. Proof: `TestDBDeletesAreSoft`, and `smoke.sh` step `delete-record` with a `deleted_at` check.
- `rec-as-sent`: The database holds the name and the value byte for byte as sent. The server holds no key and cannot read them. Proof: `TestDBVersionTwoBytesAreStoredAsSent`, and `smoke.sh`, which compares the stored value with the string sent after the create and after the update.
- `rec-no-log`: The value never appears in `server.log`. Proof: `TestDBLogsCarryUserIDAndNeverTheSentValues`, `TestRecordWritesLogUserIDAndNeverTheValue` for the create and update 500 paths, and the last section of `smoke.sh`, which searches the real log for every string it sent.
- `rec-v1-write-rejected`: A create or update without `enc_version`, or with `enc_version` 1, gets `409 {"message":"This version of Vault is out of date. Reload the app."}` and writes nothing. Proof: `TestDBVersionOneWritesGet409AndChangeNothing`, and `smoke.sh` step `version-1-write`, one live `POST /categories`.
- `rec-v1-read`: A record row that holds `enc_version` 1, from before the redesign, is returned as stored with `"enc_version":1`. The server does not decrypt it. Proof: `TestDBVersionOneRowsReadAsStored`, and `smoke.sh` step `read-mixed`, which seeds a version 1 item and record with `psql`.

## How to get to it (user POV)

- The user opens an item on the frontend. In the record dialog, `RecordModal`, the user adds, views, edits, or deletes records.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0, and user A has an item with ID `<item>`.

Steps:

- **Create.** Run `scripts/api.sh a good POST /records '{"name":"password","value":"hunter2-verify","item_id":<item>,"enc_version":2}'`. The status is `201`, and the body has `"value":"hunter2-verify"`.
- **Read.** Run `scripts/api.sh a good GET '/records?itemId=<item>'`. The status is `200`. The `records` list has the name `password` with the value `hunter2-verify`.
- **Check the stored row.** Run `docker exec vault-verify-pg psql -U vault -d vault -tAc "select value, enc_version from records where id=<id>"`. The output equals the sent value and `2`.
- **Update.** Run `scripts/api.sh a good PUT /records/<id> '{"name":"password","value":"new-verify","enc_version":2}'`. The status is `200`. A read shows `new-verify`, and the database holds it.
- **Set a type.** With a type `<type>` from [record-types.md](record-types.md), run the update above with `"record_type_id":<type>`. The status is `200`, and `record_type` is the type. Run it without the field, and `record_type` is still the type. Run it with `"record_type_id":null`, and `record_type` is null.
- **Delete.** Run `scripts/api.sh a good DELETE /records/<id>`. The status is `204`. A read no longer shows the record. In the database, `deleted_at` is set.
- **Delete again.** Run the same `DELETE` a second time. The status is `404` and the body is `{"message":"not found"}`.
- **Version 1 write.** Run the create above without `enc_version`, then with `"enc_version":1`. Both get the 409 above, and the row count does not change. `TestDBVersionOneWritesGet409AndChangeNothing` proves the same for a user with a key bundle and for one without.
- **Check the log.** Run `grep -c -e hunter2-verify -e new-verify <evidence>/server.log`. The output is `0`.

For random base64 names and values, and for a version 1 row that a SQL seed inserted, run `scripts/journeys/smoke.sh`. It passes when the stored values equal the strings sent, the reads return the same strings, a seeded version 1 item reads back with a version 1 and a version 2 record, a version 1 `POST /categories` gets 409, and `server.log` holds none of the strings.

## Gotchas

- Use a value that ends in `-verify`. A common word could match other text in the log or the database.
- Handlers log fields such as `user_id`, `item_id` and `record_id`, never a request or a value. `TestDBLogsCarryUserIDAndNeverTheSentValues` checks that the failure paths log `user_id` and not a value. A clean log after a successful call proves little, so the live check is `grep -c` on `server.log` plus `user_id` on its lines.
- The server holds no encryption key. It cannot read a value, so a stored value is never checked or decoded on read.
- Each row has its own `enc_version`. A version 2 record can sit under a version 1 item, and `GET /records` returns the item's `enc_version` beside its name.
- Records sort by `name` in SQL. Version 2 names sort by ciphertext, so the frontend sorts them.
- A 500 body is `{"message":"internal error (request ID <id>)"}`. It never holds SQL or other library error text. The same ID is in the `X-Request-Id` header and the server log.
- A write without `enc_version` counts as version 1 and gets `409`, for every user. The 409 comes before the item or record lookup, so a version 1 write to a missing item or to another user's item gets 409, not 404. `services/encversion_db_test.go` proves it, against a real Postgres, for create and update on categories, items, records and record types, and that no row changes. `journeys/smoke.sh` drives one live case, a `POST /categories`.
- `name` and `value` need at least 1 character. An empty string gets 400 from the OpenAPI validator, and the spec sets no maximum.
