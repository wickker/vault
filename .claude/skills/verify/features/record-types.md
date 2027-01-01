# Record types

A user names their own record types, such as "Membership Number". Each type has a name and a setting that says whether the app hides a value of that type. The user can create, list, update, and delete types. A record can point at one ([records.md](records.md)).

## Sub-features

- `type-create`: Create a type with `name` and `is_hidden`. The name comes back exactly as sent. Proof: `TestDBRecordTypesKeepTheSentNameAndHideSetting`, and `journeys/smoke.sh` step `create-record-type`.
- `type-list`: List the user's live types, oldest first. Proof: `TestDBRecordTypesKeepTheSentNameAndHideSetting`, and `smoke.sh` steps `list-record-types` and `b-lists-record-types`.
- `type-count`: Each listed type has `record_count`, the number of live records in live items that use it. Proof: `TestDBRecordCountHoldsOnlyLiveRecordsInLiveItems`, and `smoke.sh` step `count-record-types`.
- `type-update`: Replace the name and `is_hidden`. Proof: `TestDBRecordTypesKeepTheSentNameAndHideSetting`, and `smoke.sh` step `update-record-type`, which reads the row back.
- `type-delete`: Soft-delete a type, whether or not records use it. A deleted type leaves the list, and a `PUT` or a second `DELETE` gets 404. Records that use it still read back with it. Proof: `TestDBDeletedRecordTypeLeavesTheListAndIsNotFound`, `TestDBDeletesAreSoft`, `TestDBRecordWithDeletedTypeReadsBackAndStaysEditable`, and `smoke.sh` steps `delete-record-type`, `delete-record-type-again` and `edit-record-with-deleted-type`.
- `type-rename`: One update shows on every record that uses the type. Proof: `TestDBRenamedRecordTypeShowsOnEveryRecord`.
- `type-isolation`: User B cannot update or delete A's type, and does not see it. Proof: `TestDBOtherUsersRowsAreNotFound`, and `smoke.sh` steps `b-updates-record-type` and `b-deletes-record-type`.
- `type-enc-version`: A write with `enc_version` 1, or none, gets 409 and changes nothing. Proof: `TestDBVersionOneWritesGet409AndChangeNothing`.
- `type-logs`: No log line holds a sent name. Proof: `TestDBRecordTypeLogsNeverHoldTheSentName`, and the `server.log` check at the end of `smoke.sh`.

## How to get to it (user POV)

- The frontend has no screen for record types yet, so only the API reaches them.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0.

Steps:

- **Create.** Run `scripts/api.sh a good POST /record-types '{"name":"n","is_hidden":true,"enc_version":2}'`. The status is `201`, and the body has an `id`.
- **List.** Run `scripts/api.sh a good GET /record-types`. The status is `200`, and the array contains the type with `record_count` 0.
- **Update.** Run `scripts/api.sh a good PUT /record-types/<id> '{"name":"m","is_hidden":false,"enc_version":2}'`. The status is `200`. List again, and the list shows `m` with `is_hidden` false.
- **Delete.** Run `scripts/api.sh a good DELETE /record-types/<id>`. The status is `204`, and the list no longer shows the type. Run it again, and the status is `404`.
- **Check the row.** Run `docker exec vault-verify-pg psql -U vault -d vault -tAc "select name, is_hidden, enc_version, deleted_at is not null from record_types where id=<id>"`. The output is `m|f|2|t`.

## Gotchas

- `is_hidden` is required on both writes. A body without it gets `400` from the OpenAPI validator.
- The server cannot read a name, so it allows two types with the same name.
- `records.record_type_id` is a foreign key, so a hard `DELETE` of a type's row fails while any record, even a soft-deleted one, points at it. `smoke.sh` step `hard-delete-used-type` checks it with `psql`.
