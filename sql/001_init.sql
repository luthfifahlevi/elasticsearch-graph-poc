-- Minimal schema for PoC
CREATE TABLE IF NOT EXISTS assets (
    urn TEXT PRIMARY KEY,
    name TEXT,
    type TEXT,
    service TEXT,
    props JSONB DEFAULT '{}'::jsonb
);

CREATE TABLE IF NOT EXISTS lineage_graph (
    src_urn TEXT NOT NULL,
    dst_urn TEXT NOT NULL,
    edge_type TEXT DEFAULT 'data',
    props JSONB DEFAULT '{}'::jsonb,
    PRIMARY KEY (src_urn, dst_urn)
);
CREATE INDEX IF NOT EXISTS idx_lineage_src ON lineage_graph (src_urn);
CREATE INDEX IF NOT EXISTS idx_lineage_dst ON lineage_graph (dst_urn);

-- Seed a tiny demo graph
INSERT INTO assets (urn, name, type, service) VALUES
  ('table:orders', 'orders', 'table', 'postgres'),
  ('table:items',  'items',  'table', 'postgres'),
  ('view:v_sales', 'v_sales','view',  'postgres')
    ON CONFLICT DO NOTHING;

INSERT INTO lineage_graph (src_urn, dst_urn, edge_type)
VALUES
    ('table:orders', 'view:v_sales', 'data'),
    ('table:orders', 'table:items',  'data'),
    ('table:items',  'view:v_sales', 'data')
    ON CONFLICT DO NOTHING;