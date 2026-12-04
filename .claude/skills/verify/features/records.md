# Records

Records are the secrets. Each record is a name and a value under an item, such as the name `password` with the value `hunter2`. The user can create, read, update, and delete records. The database must store each value encrypted, and the logs must never contain a value.

## Sub-features

- `rec-create`: Add a record to an item that the user owns. The response contains the plaintext value.
- `rec-read`: `GET /records?itemId=` returns the item and its records, decrypted and sorted by name.
- `rec-update`: Change the name and the value.
- `rec-delete`: Soft-delete one record.
- `rec-at-rest`: The database stores ciphertext, not the value.
- `rec-no-log`: The value never appears in `server.log`.
- `rec-client-encrypted`: With `enc_version` 2, the browser has already encrypted the name and the value. The server stores both exactly as sent, never calls `utils.Encrypt` or `utils.Decrypt` on them, and returns them unchanged. A `PUT` with `enc_version` 2 moves a version 1 record to version 2.

## How to get to it (user POV)

- The user opens an item on the frontend. In the record dialog, `RecordModal`, the user adds, views, edits, or deletes records.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0, and user A has an item with ID `<item>`.

Steps:

- **Create.** Run `scripts/api.sh a good POST /records '{"name":"password","value":"hunter2-verify","item_id":<item>}'`. The status is `201`, and the body has `"value":"hunter2-verify"`.
- **Read.** Run `scripts/api.sh a good GET '/records?itemId=<item>'`. The status is `200`. The `records` list has the name `password` with the value `hunter2-verify`.
- **Check encryption at rest.** Run `docker exec vault-verify-pg psql -U vault -d vault -tAc "select value from records where id=<id>"`. The output is a hex string that does not contain `hunter2-verify`.
- **Update.** Run `scripts/api.sh a good PUT /records/<id> '{"name":"password","value":"new-verify"}'`. The status is `200`. A read shows `new-verify`. In the database, the value changed and is still ciphertext.
- **Delete.** Run `scripts/api.sh a good DELETE /records/<id>`. The status is `204`. A read no longer shows the record. In the database, `deleted_at` is set.
- **Delete again.** Run the same `DELETE` a second time. The status is `404` and the body is `{"message":"not found"}`.
- **Check the log.** Run `grep -c -e hunter2-verify -e new-verify <evidence>/server.log`. The output is `0`.

The steps above send no `enc_version`, so they drive version 1, and every response has `"enc_version":1`. For version 2, run `scripts/journeys/client-encrypted.sh`. It sends random base64 strings as names and values with `enc_version` 2. It passes when each row, read as hex, equals the hex of the sent string, the reads return the same strings, a version 1 item reads back with a version 1 and a version 2 record, and `server.log` holds none of the values.

## Gotchas

- Use a value that ends in `-verify`. A common word could match other text in the log or the database.
- Handlers log fields such as `user_id`, `item_id` and `record_id`, never a request or a value. `services/records_test.go` checks that the failure paths log `user_id` and not the value. A clean log after a successful call proves little, so the live check is `grep -c` on `server.log` plus `user_id` on its lines.
- Each run uses a new test encryption key. Ciphertext from one run cannot be decrypted in the next run.
- A stored value that is not valid ciphertext (not hex, too short, not a whole number of blocks, or bad padding) makes `GET /records` return `500` for that item. The server keeps running.
- Version 1 values are decrypted with one shared server key. Version 2 values are the frontend's ciphertext, and the server returns them as stored.
- Each row has its own `enc_version`. A version 2 record can sit under a version 1 item, and `GET /records` returns the item's `enc_version` beside its name.
- Records sort by `name` in SQL. Version 2 names sort by ciphertext, so the frontend sorts them.
- A 500 body is `{"message":"internal error (request ID <id>)"}`. It never holds SQL, decryption or other library error text. The same ID is in the `X-Request-Id` header and the server log.
- A user who has a key bundle gets `409` on a version 1 create or update of records. A write without `enc_version` counts as version 1. See [Migration](./migration.md).
