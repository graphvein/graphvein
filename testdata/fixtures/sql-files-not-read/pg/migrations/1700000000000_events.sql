-- Up Migration
CREATE TABLE events (id BIGINT PRIMARY KEY);
-- Down Migration
DROP TABLE events;
