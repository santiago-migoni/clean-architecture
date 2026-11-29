-- Owned by the `loyalty` module. source_id and customer_id are ids of other modules: no foreign key, modules never
-- share tables. The primary key (source, source_id) is what makes an event delivered twice count once: one award
-- per order (ORDER) and one per customer (WELCOME).
CREATE TABLE loyalty_awards (
  source      TEXT    NOT NULL CHECK (source IN ('ORDER', 'WELCOME')),
  source_id   TEXT    NOT NULL,
  customer_id TEXT    NOT NULL,
  points      INTEGER NOT NULL,
  PRIMARY KEY (source, source_id)
);
CREATE INDEX loyalty_awards_by_customer ON loyalty_awards (customer_id);
