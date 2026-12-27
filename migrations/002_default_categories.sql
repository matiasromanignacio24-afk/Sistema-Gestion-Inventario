INSERT INTO categories (name, description) VALUES
    ('Herramientas', 'Herramientas manuales y eléctricas'),
    ('Electricidad', 'Materiales y componentes eléctricos'),
    ('Seguridad Industrial', 'Elementos de protección personal y seguridad'),
    ('Gasfitería', 'Materiales y herramientas de gasfitería'),
    ('Adhesivos', 'Adhesivos, sellantes y materiales de unión')
ON CONFLICT (name_normalized) DO NOTHING;
