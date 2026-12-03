CREATE TABLE user_keys (
    clerk_user_id TEXT PRIMARY KEY,
    version SMALLINT NOT NULL,
    kdf_params JSONB NOT NULL,
    kdf_salt BYTEA NOT NULL,
    wrapped_key_password BYTEA NOT NULL,
    wrapped_key_recovery BYTEA NOT NULL,
    created_at TIMESTAMP DEFAULT current_timestamp,
    updated_at TIMESTAMP DEFAULT NULL
);

CREATE TRIGGER update_updated_at BEFORE UPDATE ON user_keys FOR EACH ROW EXECUTE PROCEDURE update_updated_at();
