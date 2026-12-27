CREATE TABLE system_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO system_settings(key,value) VALUES
    ('company_name','Bodega Central SpA'),
    ('warehouse_name','Bodega Central — Santiago'),
    ('currency','CLP'),
    ('timezone','America/Santiago')
ON CONFLICT(key) DO NOTHING;
