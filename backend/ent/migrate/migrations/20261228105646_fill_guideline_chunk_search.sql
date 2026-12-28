-- +goose Up
CREATE TRIGGER trg_guideline_chunks_search
    BEFORE INSERT OR UPDATE OF heading, content ON guideline_chunks
    FOR EACH ROW EXECUTE FUNCTION tsvector_update_trigger(search, 'pg_catalog.simple', heading, content);

-- +goose Down
DROP TRIGGER trg_guideline_chunks_search ON guideline_chunks;
