-- +goose Up
-- access_logs is append-only.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prevent_access_logs_mutation()
RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'access_logs is append-only and cannot be modified or deleted';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER trg_access_logs_no_update
    BEFORE UPDATE OR DELETE ON access_logs
    FOR EACH ROW EXECUTE FUNCTION prevent_access_logs_mutation();
CREATE TRIGGER trg_access_logs_no_truncate
    BEFORE TRUNCATE ON access_logs
    FOR EACH STATEMENT EXECUTE FUNCTION prevent_access_logs_mutation();

-- +goose Down
DROP TRIGGER trg_access_logs_no_truncate ON access_logs;
DROP TRIGGER trg_access_logs_no_update ON access_logs;
DROP FUNCTION prevent_access_logs_mutation();
