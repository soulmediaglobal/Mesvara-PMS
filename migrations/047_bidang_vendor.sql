-- Bidang vendor jadi sub menu dengan empat pilihan tetap (vendorFields di vendor.go). Nama lama disamakan, bidang lain dibiarkan.
UPDATE vendors v SET fields = n.fields FROM (
    SELECT id, array_agg(f ORDER BY pos) AS fields FROM (
        SELECT id, f, min(pos) AS pos FROM (
            SELECT id, pos, CASE lower(f)
                WHEN 'servis ac' THEN 'Service AC' WHEN 'service ac' THEN 'Service AC'
                WHEN 'servis kolam' THEN 'Service Kolam Renang' WHEN 'service kolam renang' THEN 'Service Kolam Renang'
                WHEN 'maintenance listrik' THEN 'Maintenance Listrik' ELSE f END AS f
            FROM vendors, unnest(fields) WITH ORDINALITY AS x (f, pos)
        ) renamed GROUP BY id, f
    ) one GROUP BY id
) n WHERE n.id = v.id AND n.fields <> v.fields;
