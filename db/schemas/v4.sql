ALTER TABLE categories
ALTER COLUMN name SET DATA TYPE TEXT COLLATE "unicode",
ADD COLUMN enc_version SMALLINT NOT NULL DEFAULT 1 CHECK (enc_version IN (1, 2)),
ADD CONSTRAINT categories_v1_name_length CHECK (enc_version = 2 OR char_length(name) <= 255);

ALTER TABLE items
ALTER COLUMN name SET DATA TYPE TEXT COLLATE "unicode",
ADD COLUMN enc_version SMALLINT NOT NULL DEFAULT 1 CHECK (enc_version IN (1, 2)),
ADD CONSTRAINT items_v1_name_length CHECK (enc_version = 2 OR char_length(name) <= 255);

ALTER TABLE records
ALTER COLUMN name SET DATA TYPE TEXT COLLATE "unicode",
ADD COLUMN enc_version SMALLINT NOT NULL DEFAULT 1 CHECK (enc_version IN (1, 2)),
ADD CONSTRAINT records_v1_name_length CHECK (enc_version = 2 OR char_length(name) <= 255);
