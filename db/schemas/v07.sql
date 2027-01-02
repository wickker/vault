CREATE TABLE record_types (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    is_hidden BOOLEAN NOT NULL,
    clerk_user_id TEXT NOT NULL,
    enc_version SMALLINT NOT NULL CHECK (enc_version = 2),
    created_at TIMESTAMP DEFAULT current_timestamp,
    updated_at TIMESTAMP DEFAULT NULL,
    deleted_at TIMESTAMP DEFAULT NULL
);

CREATE TRIGGER update_updated_at BEFORE UPDATE ON record_types FOR EACH ROW EXECUTE PROCEDURE update_updated_at();

CREATE INDEX record_types_clerk_user_id_idx ON record_types (clerk_user_id);
