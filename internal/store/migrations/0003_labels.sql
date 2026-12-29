-- Domain models can carry labels in other languages. Give the domains that came
-- with earlier versions their Vietnamese ones, where the label is unchanged.
CREATE FUNCTION pg_temp.translated(item jsonb) RETURNS jsonb LANGUAGE sql AS $$
    SELECT coalesce((SELECT item || jsonb_build_object('labels', jsonb_build_object('vi', vi))
        FROM (VALUES ('Customer', 'Khách hàng'), ('Supplier', 'Nhà cung cấp'), ('Name', 'Tên'), ('Company name', 'Tên công ty'),
            ('Phone', 'Điện thoại'), ('Address', 'Địa chỉ'), ('Tax code', 'Mã số thuế'), ('Country', 'Quốc gia'),
            ('Contact of', 'Người liên hệ của')) known (label, vi)
        WHERE label = item->>'label'), item)
$$;
UPDATE models SET definition = pg_temp.translated(definition)
    || jsonb_build_object('attributes', (SELECT jsonb_agg(pg_temp.translated(a) ORDER BY n)
        FROM jsonb_array_elements(definition->'attributes') WITH ORDINALITY x (a, n)))
    || CASE WHEN jsonb_typeof(definition->'links') = 'array' AND definition->'links' <> '[]' THEN
        jsonb_build_object('links', (SELECT jsonb_agg(pg_temp.translated(l) ORDER BY n)
            FROM jsonb_array_elements(definition->'links') WITH ORDINALITY x (l, n)))
        ELSE '{}' END
WHERE entity_type IN ('customer', 'supplier');
DROP FUNCTION pg_temp.translated;
