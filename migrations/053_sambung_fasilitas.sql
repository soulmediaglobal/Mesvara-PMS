-- Fasilitas dan barang yang dicentang di pendaftaran menunjuk ke daftar di Konfigurasi. Cukup ada atau tidak,
-- karena jumlah, merek, dan lokasi barang dicatat di unit_items.
CREATE TABLE unit_facilities (
    unit_id   BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE,
    option_id BIGINT NOT NULL REFERENCES property_options (id),
    PRIMARY KEY (unit_id, option_id)
);
CREATE INDEX unit_facilities_option_idx ON unit_facilities (option_id);

-- Pilihan bawaan dicocokkan lewat urutannya, karena nama dan jenisnya bisa sudah diganti di Konfigurasi. Sisanya lewat nama.
CREATE TEMP TABLE facility_match ON COMMIT DROP AS
SELECT DISTINCT ON (u.id, f.name) u.id AS unit_id, f.name, COALESCE(b.id, o.id) AS option_id
FROM villa_units u CROSS JOIN LATERAL unnest(u.facilities) AS f (name)
LEFT JOIN (SELECT p.id, n.old FROM (SELECT id, row_number() OVER (ORDER BY id) AS pos FROM property_options WHERE list IN ('fasilitas', 'barang') AND builtin) p
    JOIN (VALUES (1, 'taman'), (2, 'parkir mobil'), (3, 'ac'), (4, 'tv'), (5, 'kulkas'), (6, 'setrika'), (7, 'dispenser'), (8, 'water heater'), (8, 'air panas'),
        (9, 'mesin cuci'), (10, 'kipas angin'), (11, 'rice cooker'), (12, 'microwave'), (13, 'kompor'), (14, 'hair dryer')) AS n (pos, old) ON n.pos = p.pos) b ON b.old = lower(f.name)
LEFT JOIN property_options o ON o.list IN ('fasilitas', 'barang') AND lower(o.name) = lower(f.name)
WHERE COALESCE(b.id, o.id) IS NOT NULL;
INSERT INTO unit_facilities (unit_id, option_id) SELECT DISTINCT unit_id, option_id FROM facility_match;

-- Kolom lama tinggal berisi yang tidak ada di daftar, misalnya Dapur dan WiFi. Hanya bisa dilepas, tidak bisa ditambah.
UPDATE villa_units u SET facilities = ARRAY(SELECT f.name FROM unnest(u.facilities) WITH ORDINALITY AS f (name, pos)
    WHERE NOT EXISTS (SELECT 1 FROM facility_match m WHERE m.unit_id = u.id AND m.name = f.name) ORDER BY f.pos)
WHERE facilities <> '{}';
DROP TABLE facility_match;
