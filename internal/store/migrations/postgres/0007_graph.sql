-- Version 7 masks the credentials an earlier version stored, in Go (sqlstore.maskStoredSecrets, ADR 0122)
-- An older program that was indexing while the store was upgraded must not write plain text into it: the columns have no default, so its inserts fail
ALTER TABLE fact_cache ADD COLUMN credentials_masked INTEGER NOT NULL DEFAULT 1;
ALTER TABLE fact_cache ALTER COLUMN credentials_masked DROP DEFAULT;
ALTER TABLE index_runs ADD COLUMN credentials_masked INTEGER NOT NULL DEFAULT 1;
ALTER TABLE index_runs ALTER COLUMN credentials_masked DROP DEFAULT;
