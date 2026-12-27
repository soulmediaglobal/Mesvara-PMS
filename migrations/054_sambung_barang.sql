-- Barang di tab Ruangan dan Fasilitas menunjuk ke daftar di Konfigurasi, jadi namanya ikut berubah kalau diganti di sana.
-- Kolom name tetap diisi saat disimpan, dan hanya dibaca untuk barang lama yang tidak ada di daftar.
ALTER TABLE unit_items ADD COLUMN option_id BIGINT REFERENCES property_options (id);
CREATE INDEX unit_items_option_idx ON unit_items (option_id);

-- Pilihan bawaan dicocokkan lewat urutannya, karena nama dan jenisnya bisa sudah diganti di Konfigurasi. Sisanya lewat nama.
UPDATE unit_items i SET option_id = p.id
FROM (SELECT id, row_number() OVER (ORDER BY id) AS pos FROM property_options WHERE list IN ('fasilitas', 'barang') AND builtin) p
JOIN (VALUES (3, 'ac'), (4, 'tv'), (5, 'kulkas'), (6, 'setrika'), (7, 'dispenser'), (8, 'water heater'), (8, 'air panas'),
    (9, 'mesin cuci'), (10, 'kipas angin'), (11, 'rice cooker'), (12, 'microwave'), (13, 'kompor'), (14, 'hair dryer')) AS n (pos, old) ON n.pos = p.pos
WHERE lower(i.name) = n.old;
UPDATE unit_items i SET option_id = o.id FROM property_options o WHERE i.option_id IS NULL AND o.list = 'barang' AND lower(o.name) = lower(i.name);
