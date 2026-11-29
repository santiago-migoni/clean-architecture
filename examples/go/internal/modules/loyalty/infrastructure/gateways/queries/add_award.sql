-- ON CONFLICT DO NOTHING: a second award for the same source is ignored, never added and never replaced.
INSERT INTO loyalty_awards (source, source_id, customer_id, points) VALUES (?, ?, ?, ?)
ON CONFLICT (source, source_id) DO NOTHING;
