ALTER TABLE records ADD COLUMN record_type_id INTEGER NULL REFERENCES record_types (id);
