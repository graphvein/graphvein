-- see https://svc:{{P:sql-comment}}@h.example.net
CREATE TABLE accounts (
  id bigint PRIMARY KEY,
  password text DEFAULT '{{P:sql-secret-column}}',
  callback text DEFAULT 'https://svc:{{P:sql-default}}@h.example.net/?token={{P:sql-default-query}}' CHECK (callback <> 'https://svc:{{P:sql-check}}@h.example.net')
);
COMMENT ON COLUMN accounts.callback IS 'like https://svc:{{P:sql-column-comment}}@h.example.net';
CREATE ROLE bob LOGIN PASSWORD '{{P:sql-role}}';
CREATE SUBSCRIPTION s CONNECTION 'host=db user=svc password={{P:sql-subscription}}' PUBLICATION p;
CREATE VIEW v AS SELECT 'https://svc:{{P:sql-view}}@h.example.net' AS u FROM accounts;
INSERT INTO accounts VALUES (1, 'x', 'https://svc:{{P:sql-insert}}@h.example.net');
