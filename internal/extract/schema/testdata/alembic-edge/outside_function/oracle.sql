CREATE FUNCTION create_hypertable(t text, c text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE format('CREATE INDEX %I ON %I (%I)', t || '_' || c || '_idx', t, c);
END $$;
