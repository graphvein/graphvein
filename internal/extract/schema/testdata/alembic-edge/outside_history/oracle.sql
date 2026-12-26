CREATE FUNCTION add_history(t text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE 'CREATE TABLE ' || t || '_history (id int)';
END $$;
