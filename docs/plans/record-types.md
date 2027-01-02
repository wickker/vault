# Record types plan

## Status: plan and frames approved 2027-01-01. Every PR but S2 is merged into `release/record-types`. Nothing is released

## What changes

You can name your own record type, such as "Membership Number", beside the eight built-in ones.

- The Type list gets a "New type" button. It opens a short form in the same sheet: a name and a "Hide value" switch, which starts on.
- The app saves the name in title case, and refuses a name you already have.
- Your types show in the Type list of every item. You can rename, re-hide or delete each one from there, or swipe its row left to delete it.
- A record with a hidden type gets the same stars and eye button that Password has today.
- The backend gets a `record_types` table, four endpoints, and a link from a record to its type.

Frames: `../../../Wiki/Personal/Projects/Vault/record-types-hifis.html` from the repo root. Diagrams: `record-types-explainer.html` in the same folder.

## How it works today

A record's type is its `name`. The browser encrypts it, so the server stores ciphertext and can't read, compare or validate a type. The frontend parses the decrypted name against a fixed list of eight, and shows any other name as `Secret`. Two files decide to hide a value by comparing the name to `Password` or `Pin` (`Item/index.tsx` and `Item/RecordTile/index.tsx`).

Records load one item at a time. No call lists the types used across items, so reuse needs a stored list.

## Design

### Data

`v07.sql` adds the table. `v08.sql` adds the link.

```sql
CREATE TABLE record_types (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,                          -- sealed by the browser
    is_hidden BOOLEAN NOT NULL,
    clerk_user_id TEXT NOT NULL,
    enc_version SMALLINT NOT NULL CHECK (enc_version = 2),
    created_at TIMESTAMP DEFAULT current_timestamp,
    updated_at TIMESTAMP DEFAULT NULL,
    deleted_at TIMESTAMP DEFAULT NULL
);
-- plus the update_updated_at trigger and an index on clerk_user_id

ALTER TABLE records ADD COLUMN record_type_id INTEGER NULL REFERENCES record_types (id);
```

- `record_type_id` is null for a built-in type. Every record that exists today stays as it is.
- The link makes a rename one write. Storing the name on each record would mean loading and re-encrypting every record that uses it.
- The foreign key is the first in this schema. It stops a cleanup of soft-deleted rows from removing a type that a live record still uses.
- A record with a custom type stores the sealed word `Pin` in `records.name`. Only a frontend that doesn't know custom types reads it. That frontend hides a value only when the name is `Password` or `Pin`, so any other word would show a hidden value in the clear. A copy of the type's name would also go stale on the first rename.

### API

| Call | Behaviour |
| --- | --- |
| `GET /record-types` | The caller's live types: `id`, `name`, `is_hidden`, `enc_version`, and `record_count`, the number of live records in live items that use the type |
| `POST /record-types` | Creates one. 201 |
| `PUT /record-types/{recordTypeId}` | Replaces the name and `is_hidden`. 200, or 404 when it's deleted or another user's |
| `DELETE /record-types/{recordTypeId}` | Soft delete. 204, whether or not records use it |
| `GET /records` | Each record gains `record_type`, the whole type or null. It includes a deleted type, so a record keeps its name |
| `POST /records`, `PUT /records/{recordId}` | Accept `record_type_id` and return `record_type` |

- A write with `enc_version` 1 or none gets the existing 409.
- `PUT /records/{recordId}` treats three cases differently. A number sets the type, null clears it, and a missing field leaves it alone. A tab still running the old frontend never sends the field, so it can't wipe a custom type. It also can't change one: if you pick another type in that tab, the record keeps its custom type. This needs `nullable-type: true` in `openapi/modelsconfig.yaml` and the `oapi-codegen/nullable` package. A prototype on 2027-01-01 generated, built and told the three cases apart with the pinned v2.4.1.
- A `record_type_id` must be the caller's live type. Anything else gets 404 and writes nothing. The one exception is a PUT that sends the deleted type the record already has, so that record can still be edited. The check is inside the same SQL statement as the write. A prototype on 2027-01-01 passed all of these cases on Postgres 17.

### Frontend

One type replaces the name comparisons:

```ts
type RecordTypeRef =
  | { kind: 'builtin'; name: BuiltInRecordType }
  | { kind: 'custom'; id: number }

type CustomRecordType =
  | { id: number; unreadable: false; name: string; isHidden: boolean }
  | { id: number; unreadable: true; isHidden: boolean }
```

A readable `Record` carries its `type`, already resolved. Two helpers, `recordTypeLabel` and `isValueHidden`, answer what the tile and the page ask. A record whose custom type won't decrypt shows "Couldn't decrypt" in red as its name and hides its value (frame `I1-d`). The value can still be shown and copied.

Every write of a record with a custom type seals `Pin` as its name and sends `record_type_id`. A write with a built-in type sends null.

`RecordTypeSelect` replaces the generic `Select` in the record form. Its sheet is always in one of three views: `list`, `new` or `edit` with a type. Item categories keep `Select`.

Creating a type uses `createThenBind`: a POST sealed for row `pending`, then a PUT sealed for the real ID. The type is saved when you tap "Add type", not when you save the record.

Six rules for the sheet and the item page:

1. The sheet closes on an outside click only when the click lands on its own backdrop. Today `Menu` closes on any click outside it. A click on Delete in the confirm dialog, or on the X of an error toast, would close the form and lose what you typed.
2. A second tap on Add type, Save or Delete does nothing while the first request runs. The button's spinner doesn't block taps today, and two creates would make two types with one name.
3. After Add type, focus goes to Value. By default `useDialog` returns it to the Type button.
4. Turning Hide value on hides the value of every record of that type, including one you revealed earlier. `ItemPage` keeps a list of revealed records, so the update clears it.
5. Swiping one of your types left works as it does on a vault item, through the same `SwipeX`: red with "Delete" shows behind the row, and past 140 px "Are you sure?" opens. Cancel slides the row back. Built-in types don't swipe. The edit icon, then the trash icon, does the same without a swipe.
6. A name too wide for the Type field or its row in the list ends in an ellipsis. On the item page it wraps, and a name with no spaces breaks mid-word. Without that break, 30 capital Ws push the copy icon off a 390 px screen.

### Deleting a type

A delete marks the type's row as deleted and keeps it. Records still point at the row, so they still show its name and follow its hide setting. The type leaves the Type list, so you can't pick it for another record, rename it or change its hide setting. You can still edit a record that has it, or move that record to another type. If you later add a type with the same name, it's a separate type, and the old records stay on the deleted one.

The dialog says how many records use the type:

| Records | Text after "Do you really want to delete this type?" |
| --- | --- |
| 0 | No records use it. |
| 1 | 1 record uses it and will still show “Membership Number”. You won't be able to pick it again. |
| 2 or more | 3 records use it and will still show “Membership Number”. You won't be able to pick it again. |

It leaves out "This process cannot be undone", which the item and record dialogs keep. Deleting a type loses no data, and you can add the type again.

The number comes from `record_count`. The app fetches the types again each time the record form opens, so the number is current as of then.

### Name rules

All of these run in the browser, in one pure module, `src/utils/functions/recordTypeName.ts`.

1. Clean: Unicode NFC, trim, and turn each run of spaces into one.
2. Title case: capitalise the first letter of each word that has no capital. Leave a word with a capital as typed, so `iCloud ID` stays. Keep `a`, `an`, `and`, `at`, `for`, `in`, `of`, `on`, `or`, `the` and `to` in lowercase unless they come first, so `date of birth` becomes `Date of Birth`.
3. Check, in this order:

| Check | Message |
| --- | --- |
| Empty after cleaning | Enter a name. |
| Over 30 characters | Use 30 characters or fewer. |
| No letter or number in any script | Include a letter or number. |
| Same as a built-in type or one of yours, ignoring case | You already have “Pin”. |

4. A message shows when you leave the field or tap the button. After that it updates on each keystroke and clears once the name is valid.
5. "Saves as" shows while you type, only when the saved name differs from what you typed.
6. The input sets `autocapitalize="none"` and `autocorrect="off"`. Otherwise a phone keyboard capitalises every word and rule 2 would keep "Of".
7. When the name exists, the button changes from "Add type" to "Use Pin". It selects that type and closes the sheet. Update Type keeps "Save".

An ordinary 30-character name fits the one-line message slot at 390 px wide. Wide letters, such as 30 capital Ws, don't. The message and the "Use" button each stay on one line and end in an ellipsis when the name doesn't fit.

## Decisions

| # | Decision | Choice | Settled by |
| --- | --- | --- | --- |
| 1 | Flow | A "New type" step inside the Type sheet | Owner, 2027-01-01 |
| 2 | Hide value default | On | Owner, 2027-01-01 |
| 3 | Rename and delete | In the first version | Owner, 2027-01-01 |
| 4 | Hide value belongs to | The type, so a change applies to every record that uses it | Owner, 2027-01-01 |
| 5 | Deleting a type in use | Allowed. Records still show its name and keep its hide setting | Owner, 2027-01-01 |
| 6 | Generate button | Password only, as today | Owner, 2027-01-01 |
| 7 | What the server can see | `is_hidden`, and which records share a type. Never a name | Owner, 2027-01-01 |
| 8 | Two devices adding the same name at the same moment | Makes two types, and you delete one. The server can't compare encrypted names | Owner, 2027-01-01 |
| 9 | Swipe left to delete | Same behaviour as vault items, with the confirm dialog | Owner, 2027-01-01 |
| 10 | Loader for your types | Centred in the sheet | Owner, 2027-01-01 |
| 11 | The word "Type" | Kept. The record form already says it, and "Category" names the groups that items belong to | Owner, 2027-01-01 |
| 12 | Count in the delete dialog | Says how many records use the type | Owner, 2027-01-01 |
| 13 | "This process cannot be undone" | Left out of the type dialog only | Owner, 2027-01-01 |
| 14 | "New type" button | A plus icon on the left. Every add button in the app has that plus, and every icon on a text button is on the left | Owner, 2027-01-01 |
| 15 | Where you edit a type | An edit icon on each of your types in the list (`L1-b`), not a page in Profile | Owner, 2027-01-01 |
| 16 | When a type is saved | At "Add type", not when the record is saved | Owner, 2027-01-01 |
| 17 | A name that exists | The button becomes "Use Pin" (`N1-g`) | Owner, 2027-01-01 |
| 18 | A blank name | "Enter a name." (`N1-d`). The other forms keep their message | Owner, 2027-01-01 |
| 19 | "Saves as" line | Green, and only when the saved name differs (`N1-b`) | Owner, 2027-01-01 |
| 20 | Sheet titles | Large "New Type" and "Update Type". Update Type has the trash icon in place of X | Owner, 2027-01-01 |
| 21 | "New type" button's place | Pinned under the list, and off until your types load | Owner, 2027-01-01 |
| 22 | Types fail to load | A message and Retry in the list, with no toast (`L1-f`) | Owner, 2027-01-01 |
| 23 | You delete the type you had picked | A new record goes back to Password (`L2-a`). A saved one keeps the name (`L2-b`) | Owner, 2027-01-01 |
| 24 | New visuals | The loading row (`L1-e`), a long name on two lines (`I1-c`), a red name when only the type won't decrypt (`I1-d`), and an outline button with a plus (`L1-b`) | Owner, 2027-01-01 |
| 25 | Changes from the wireframe | 30 characters, not 40. "Cancel", not "Back" | Owner, 2027-01-01 |

## Branches and release

Every PR targets `release/record-types` in its repo. A merge to `main` deploys, so nothing reaches production until the release PRs.

1. R-BE: with the owner's go, create a Neon restore branch. Then apply `v07.sql` and `v08.sql` to Neon `main` with `psql --single-transaction`, as `neondb_owner`, because only tables it owns give `vault_app` its rights by default. Check that `vault_app` has `SELECT`, `INSERT` and `UPDATE` on `record_types` and `USAGE` on its sequence, and that the record count is unchanged. Then merge vault's release branch, and Railway deploys it. Both files only add, so the running API keeps working between the two steps. The release also carries the fix for "Invalid DateTime" on iPhone (vault #58).
2. Check production: the live frontend still lists, adds and edits records.
3. R-FE: with the owner's go, merge the frontend's release branch. Sevalla deploys it.

R-BE goes first, because the new frontend calls `/record-types`. To roll back, revert R-FE only. Records with a custom type then show as `Pin` with the value hidden, and saving one leaves its type in place.

## Landing order and dependencies

| PR | Repo | Title | Waits for |
| --- | --- | --- | --- |
| 1 | vault | `feat(record-types): table and endpoints` | nothing |
| 2 | vault | `feat(records): link a record to its type` | 1 |
| S1 | vault | `docs(verify): end-of-phase sync` | 2 |
| 3 | vaultfrontend | `refactor(records): model a type as built-in or custom` | 2 |
| 4 | vaultfrontend | `feat(record-types): add a type from the Type list` | 3 |
| 5 | vaultfrontend | `feat(record-types): update and delete a type` | 4 |
| S2 | vaultfrontend | `docs(verify): end-of-phase sync` | 5 |
| R-BE | vault | `release: record types` | S1 and the owner's go |
| R-FE | vaultfrontend | `release: record types` | S2, R-BE live, and the owner's go |

The PRs run in one line. PRs 1 and 2 share the spec and its generated code. PRs 3 to 5 share the record form. S1 and PR 3 can run together, because they're in different repos.

Review-gated: PRs 4 and 5 change what you see and do, so each waits for the owner's review before merge.

## PR 1: table and endpoints

- [x] Depends on: nothing.
- [x] Files: `db/schemas/v07.sql`, `db/queries/record_types.sql`, `db/sqlc/*` (generated), `openapi/openapi.yaml`, `openapi/*.gen.go` (generated), `services/record_types.go`, `services/record_types_db_test.go`, `services/main_db_test.go` (helpers), `services/isolation_db_test.go`, `services/encversion_db_test.go`, `services/softdelete_db_test.go`, and verify's `features/record-types.md`, `features/README.md`, `journeys/smoke.sh` and `SKILL.md`.
- [x] Change: the table and its four endpoints, shaped like categories.
- [x] Result: a signed-in user can create, list, update and delete a type. The server never sees its name.
- [x] Unit: `make test-db` passes. New tests prove that the name comes back exactly as sent, `is_hidden` round-trips both ways, version 1 gets 409, B gets 404 on A's type, a deleted type leaves the list and then gets 404, and no log line holds the sent name.
- [x] Live: on a fresh `up.sh`, `smoke.sh` creates, updates, lists and deletes a type as A, then tries A's type as B. Pass: statuses 201, 200, 200, 204, then 404 and 404 for B. The `psql` row has `enc_version` 2 and the ciphertext that was sent.
- [x] Perf: no existing path changes. Record the median of 30 `GET /record-types` calls with 50 types beside the same for `GET /categories` with 50 rows. Fails if it's over 1.5 times as slow.

## PR 2: link a record to its type

- [x] Depends on: PR 1.
- [x] Files: `db/schemas/v08.sql`, `db/queries/records.sql`, `db/queries/record_types.sql`, `services/record_types.go`, `services/record_types_db_test.go`, `db/sqlc/*` (generated), `openapi/openapi.yaml`, `openapi/modelsconfig.yaml`, `openapi/*.gen.go` (generated), `go.mod`, `go.sum`, `services/records.go`, `services/records_test.go`, `services/records_type_db_test.go`, `services/isolation_db_test.go`, and verify's `features/records.md`, `features/record-types.md`, `journeys/smoke.sh` and `SKILL.md`.
- [x] Change: `record_type_id` on writes, `record_type` on reads, and `record_count` on `GET /record-types`. The count waits for this PR because it needs the link.
- [x] Result: a record can point at a type, and reads back with it. A client that doesn't know the field works as before.
- [x] Unit: `make test-db` passes. New tests cover a set, a clear and a missing `record_type_id`. They also cover B's type on A's record (404, row unchanged), a record whose type is deleted (reads back with the type and can still be edited), a deleted type on a new record or on a record that didn't have it (404, nothing written), and a rename that shows on two records in two items. The count is 0 for an unused type, covers two items, and leaves out deleted records, records in deleted items and B's records.
- [x] Live: `smoke.sh` creates a type, creates a record with it, edits only the value without sending the field, then sends null. Pass: `record_type` is the type, the type, then null. A hard delete of the type's row in `psql` while a record uses it fails on the foreign key.
- [x] Perf: the median of 50 `GET /records` calls for one item with 50 records, on the release branch first and then on this branch. Fails if the median rises by more than 3 ms.

## PR S1: backend sync

- [x] Run `/maintain-verification-skill` in vault and land its fixes as their own PR.

## PR 3: model a type as built-in or custom

- [x] Depends on: PR 2.
- [x] Files: `src/@types/records.ts`, `src/@types/recordTypes.ts`, `src/@types/fixtures/*`, `src/utils/constants/enums.ts`, `src/utils/functions/recordTypes.ts` and its test, `src/utils/functions/rows.ts` and its test, `src/crypto/field.ts` (adds the `record_types` table name) and `crypto.test.ts`, `src/hooks/queries/useRecord.ts`, `src/services/index.ts` (`updateRecord` lists its fields one by one, so it would drop `record_type_id`), `src/components/Item/**`, `src/services/responses.test.ts`, and verify's `capture-fixtures.sh`, `reset.sh`, `SKILL.md` and `features/records.md`.
- [x] Change: the type model above, used everywhere that compares a name today. The form still offers the eight built-in types. `reset.sh` deletes both test users' types after their records and counts them in its leftover check. Otherwise the next journey finds types sealed with a key that no longer exists.
- [x] Result: nothing looks or behaves differently for the records you have. The app can now read a record with a custom type.
- [x] Unit: `yarn vitest run` and `yarn build` pass. New tests open a record with a hidden type, a shown type, a deleted type and a type that won't decrypt. They also check the body of the PUT request: a number and the sealed name `Pin` for a custom type, null for a built-in one.
- [x] Live: `run-all.sh` passes. `screens/capture.sh` on the base and on this branch, then `pngdiff.mjs`, shows 0 changed pixels.
- [x] Live, old frontend: on `main`'s frontend against this API, open an item that has a record with a hidden custom type. Pass: it shows as `Pin` with stars, and after an edit of its value `record_type_id` in `psql` is unchanged.
- [x] Live, unreadable type: overwrite a type's ciphertext in the throwaway database and open an item that uses it. Pass: the screen matches `I1-d`, and the value can be shown and copied.
- [x] Perf: the gzipped size of the built JavaScript, base first. Fails if it grows by more than 2 kB.

## PR 4: add a type

- [x] Depends on: PR 3.
- [x] Files: `src/components/Item/RecordTypeSelect/**`, `src/components/Item/RecordModal/index.tsx`, `src/components/commons/Options/index.tsx`, `src/components/commons/Menu/index.tsx` (a title, a maximum height, a footer that stays put, and the backdrop rule), `src/hooks/queries/useRecordType.ts`, `src/services/index.ts`, `src/utils/constants/queryKeys.ts`, `src/utils/functions/recordTypeName.ts` and its test, `src/App.tsx` (the query cache honours `meta.silent`, as the mutation cache does), and verify's `features/record-types.md`, `records.md`, `auth.md`, `cross-user-isolation.md`, `smoke.sh` and `SKILL.md`.
- [x] Change: the Type list loads your types and opens the New Type form.
- [x] Keyboard: no code for it. When Name gets a normal focus, iOS moves the sheet above the keyboard and puts it back after. Tested on an iOS 27.3 simulator, in Safari and as an installed app. Placing the sheet from `visualViewport` left it stuck mid-screen in the installed app. Add type must not take focus from Name (`preventDefault` on `mousedown`), or the keyboard closes before Value gets the cursor.
- [x] Failed second save: a record that won't decrypt keeps its custom type. The form opens with that type selected, and a save sends its ID. A built-in type still opens as Password, because its name is in the part that won't decrypt.
- [x] Result: you add "Membership Number" on one item and pick it on another.
- [x] Unit: `recordTypeName.test.ts` covers every row of **Name rules**, accents, a non-Latin name, an emoji, 30 and 31 characters, and a name that differs from another only by case or spacing.
- [x] Live: `smoke.sh` adds `membership number`, saves a record with it, reloads, unlocks, and picks it on a second item. It then tries `PIN` and taps Use Pin, and tries a blank name, `***`, 31 characters, and a duplicate of 30 capital Ws. It adds `Emergency Contact Phone Number` and `WORLDWIDE MEMBERSHIP NUMBER ID` for the long-name frames. With `net_fail_start` it fails the GET, then the POST, then the PUT, and lifts each one before the next. It also double-clicks Add type, closes an error toast while the form is open, and reads which element has focus after a type is added. Pass: the screens match frames `L1-a`, `L1-e`, `L1-f`, `N1-a`, `N1-b`, `N1-d` to `N1-i`, `F2-a` to `F2-c` and `I1-a` to `I1-c`. With 30 capital Ws as the type, the copy icon stays on the item page. The double click sends one POST. Closing the toast keeps the sheet and the typed name. Focus is on Value. The HAR, the storage and the database never hold the typed name. B sees none of A's types.
- [ ] Live, on the owner's iPhone: `N1-c`. Pass: the sheet, its message and both buttons show above the keyboard. After "Add type" the cursor is in Value and the keyboard is still up. Once the keyboard closes, the sheet is back on the bottom edge. Check it in the installed app and in a Safari tab.
- [x] Perf: the time from tapping Type to the list showing, with 50 types cached, base first with the eight built-in types. Fails if the median of 20 is over 100 ms. The gzipped JavaScript may grow by at most 6 kB.
- [x] Review: the owner reviews before merge.

## PR 5: update and delete a type

- [x] Depends on: PR 4.
- [x] Files: `src/components/Item/RecordTypeSelect/**`, `src/hooks/queries/useRecordType.ts`, `src/components/Item/index.tsx`, `src/components/commons/SwipeX/index.tsx`, and verify's `features/record-types.md`, `records.md`, `items.md`, `smoke.sh` and `SKILL.md`.
- [x] Change: an edit icon on each of your types opens Update Type, which has the trash icon. Swiping a row left opens the same confirm dialog.
- [x] Swipe: `SwipeX` takes a class name, because its 80 px minimum height and round corners don't fit a 48 px row. It also cancels its 500 ms timer when you drag back. Today the timer still runs, so the dialog opens after you change your mind. The fix covers vault items too.
- [x] Accessibility: a listbox may hold only options, so the edit buttons sit outside the listbox element and line up with its rows through the grid. Each is named `Edit <type>`.
- [x] Cache: an update or delete refreshes the types and every cached item's records. If a new record had the deleted type selected, its Type goes back to Password.
- [x] Result: you fix a typo once and every record shows the new name.
- [x] Unit: the duplicate check ignores the type being edited, so `gym Number` can become `Gym Number`.
- [x] Live: `smoke.sh` adds types until there are eight, for `L1-d`. It fails an update, then a delete, with `net_fail_start`. Then, with requests working, it renames a type used by records in two items, turns Hide value off, and deletes the type. Before the delete, it reveals a value, turns Hide value off and on again, and cancels the confirm dialog once. Pass: both items show the new name, and still do after the delete. The value is plain while Hide value is off, and back to stars once it's on again. Cancel leaves Update Type open. The dialog says 2 records for that type, 1 for a type with one record and none for an unused type, and each number matches `psql`. It then swipes a second type three ways: 110 px and release (slides back, no dialog), past 140 px and back within 500 ms (no dialog), and past 140 px then Delete (one DELETE, and the row goes). It swipes a vault item past 140 px and cancels, and the item looks as it did before. The screens match `L1-b`, `L1-c`, `L1-d`, `L1-g`, `U1-a` to `U1-f`, `D1-a` to `D1-e`, `L2-a`, `L2-b` and `L3-a` to `L3-d`. Tab reaches each edit button, and Escape closes only the top dialog.
- [x] Perf: the number of requests after a rename from an item page. Pass: one PUT, one `GET /record-types` at most, and one `GET /records` for the open item. Fails if it refetches items that aren't on screen.
- [x] Review: the owner reviews before merge.

## PR S2: frontend sync

- [ ] Run `/maintain-verification-skill` in vaultfrontend and land its fixes as their own PR.

## What stays unproven

- The keyboard on a real iPhone. A simulator passed, and PR 4 repeats the check on the owner's phone. One open iOS bug remains: after you turn the phone to landscape and back, the keyboard covers the sheet's buttons in the installed app until you close it ([WebKit 336381](https://bugs.webkit.org/show_bug.cgi?id=336381)).
