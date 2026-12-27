-- Remove only the starter categories and organization defaults inserted from the Stitch sample screens.
-- Keep products intact and clear their references before removing those sample categories.
UPDATE products
SET category_id = NULL
WHERE category_id IN (
    SELECT id FROM categories
    WHERE name_normalized IN ('herramientas','electricidad','seguridad industrial','gasfitería','adhesivos')
);
DELETE FROM categories
WHERE name_normalized IN ('herramientas','electricidad','seguridad industrial','gasfitería','adhesivos');
DELETE FROM system_settings
WHERE (key = 'company_name' AND value = 'Bodega Central SpA')
   OR (key = 'warehouse_name' AND value = 'Bodega Central — Santiago');
