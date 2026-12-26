-- Version 7 masks the credentials an earlier version stored, in Go (sqlstore.maskStoredSecrets, ADR 0122)
-- The columns exist for the statements both databases share: two programs never write one SQLite store at a time (the index lock)
ALTER TABLE fact_cache ADD COLUMN credentials_masked INTEGER;
ALTER TABLE index_runs ADD COLUMN credentials_masked INTEGER;
